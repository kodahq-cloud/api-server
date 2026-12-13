package service_test

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"

	"github.com/google/uuid"
)

// memActivityRepo is an in-memory ActivityRepository that mimics the Postgres behavior
// (idempotent inserts, server-assigned created_at, (created_at, id) ordering, retention filtering).
type memActivityRepo struct {
	rows      map[string]*domain.ProjectActivity
	clock     time.Time
	purgeArgs []string
}

func newMemActivityRepo() *memActivityRepo {
	return &memActivityRepo{
		rows:  make(map[string]*domain.ProjectActivity),
		clock: time.Now().UTC().Add(-time.Hour),
	}
}

func (r *memActivityRepo) InsertProjectActivities(ctx context.Context, activities []*domain.ProjectActivity) error {
	for _, a := range activities {
		if _, exists := r.rows[a.ID]; exists {
			continue
		}
		r.clock = r.clock.Add(time.Millisecond)
		cp := *a
		cp.CreatedAt = r.clock
		r.rows[a.ID] = &cp
	}
	return nil
}

func (r *memActivityRepo) ListProjectActivities(ctx context.Context, projectID string, cutoff time.Time, after *domain.ActivityCursor, limit int) ([]*domain.ProjectActivity, error) {
	var list []*domain.ProjectActivity
	for _, a := range r.rows {
		if a.ProjectID != projectID || a.OccurredAt.Before(cutoff) {
			continue
		}
		if after != nil {
			if a.CreatedAt.Before(after.CreatedAt) || (a.CreatedAt.Equal(after.CreatedAt) && a.ID <= after.ID) {
				continue
			}
		}
		cp := *a
		list = append(list, &cp)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].ID < list[j].ID
		}
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (r *memActivityRepo) PurgeExpiredProjectActivities(ctx context.Context, workspaceID string, batchSize int) (int64, error) {
	r.purgeArgs = append(r.purgeArgs, workspaceID)
	return 0, nil
}

var _ ports.ActivityRepository = (*memActivityRepo)(nil)

type activityFixture struct {
	svc      ports.ActivityService
	repo     *memActivityRepo
	wsRepo   *mockWorkspaceRepository
	projRepo *mockProjectRepository
	userRepo *mockUserRepository
}

func newActivityFixture(wsType domain.WorkspaceType, endsAt *time.Time) *activityFixture {
	ctx := context.Background()
	f := &activityFixture{
		repo:     newMemActivityRepo(),
		wsRepo:   newMockWorkspaceRepository(),
		projRepo: newMockProjectRepository(),
		userRepo: newMockUserRepository(),
	}
	f.svc = service.NewActivityService(f.repo, f.projRepo, f.wsRepo, f.userRepo)

	_ = f.wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Name: "WS", Type: wsType, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: endsAt})
	_ = f.wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-owner", WorkspaceID: "ws-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})
	_ = f.wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-member", WorkspaceID: "ws-1", UserID: "usr-member", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive})
	_ = f.wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-noproj", WorkspaceID: "ws-1", UserID: "usr-noproj", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive})
	_ = f.projRepo.CreateProject(ctx, &domain.Project{ID: "proj-1", WorkspaceID: "ws-1", Name: "P", Status: domain.ProjectStatusActive})
	_ = f.projRepo.CreateProjectUser(ctx, &domain.ProjectUser{ID: "pu-1", ProjectID: "proj-1", UserID: "usr-member", Role: domain.ProjectRoleMember})
	_ = f.userRepo.Create(ctx, &platformdomain.User{ID: "usr-owner", Name: "Olivia Owner", Email: "owner@test.com", Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: endsAt})
	_ = f.userRepo.Create(ctx, &platformdomain.User{ID: "usr-member", Name: "", Email: "member@test.com", Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: endsAt})
	return f
}

func newActivity(occurred time.Time) *domain.ProjectActivity {
	return &domain.ProjectActivity{
		ID:         uuid.NewString(),
		EntityType: domain.ActivityEntityRequest,
		EntityID:   uuid.NewString(),
		Action:     domain.ActivityActionUpdated,
		EntityName: "enc-name",
		Details:    "enc-details",
		OccurredAt: occurred,
	}
}

func TestActivityService_Push_StoresEntriesWithServerSideIdentity(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)

	a := newActivity(time.Now().UTC().Add(-time.Minute))
	// Values the client must not be able to choose.
	a.WorkspaceID = "ws-spoofed"
	a.ActorID = "usr-spoofed"
	a.ActorName = "Spoofed"
	a.ProjectID = "proj-spoofed"

	accepted, wsID, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{a})
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if wsID != "ws-1" || len(accepted) != 1 || accepted[0] != a.ID {
		t.Fatalf("unexpected result: ws=%q accepted=%v", wsID, accepted)
	}
	stored := f.repo.rows[a.ID]
	if stored == nil {
		t.Fatal("entry was not stored")
	}
	if stored.WorkspaceID != "ws-1" || stored.ProjectID != "proj-1" || stored.ActorID != "usr-owner" || stored.ActorName != "Olivia Owner" {
		t.Fatalf("identity fields must come from the server, got %+v", stored)
	}
	if stored.EntityName != "enc-name" || stored.Details != "enc-details" {
		t.Fatalf("opaque fields must be stored untouched, got %+v", stored)
	}
}

func TestActivityService_Push_ActorNameFallsBackToEmail(t *testing.T) {
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	a := newActivity(time.Now().UTC())
	if _, _, err := f.svc.PushProjectActivities(context.Background(), "proj-1", "usr-member", []*domain.ProjectActivity{a}); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if got := f.repo.rows[a.ID].ActorName; got != "member@test.com" {
		t.Fatalf("expected email fallback, got %q", got)
	}
}

func TestActivityService_Push_IsIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	a := newActivity(time.Now().UTC())

	for i := 0; i < 3; i++ {
		if _, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{a}); err != nil {
			t.Fatalf("push %d failed: %v", i, err)
		}
	}
	if len(f.repo.rows) != 1 {
		t.Fatalf("expected 1 stored entry after repeated pushes, got %d", len(f.repo.rows))
	}
}

func TestActivityService_Push_AccessControl(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	acts := func() []*domain.ProjectActivity { return []*domain.ProjectActivity{newActivity(time.Now().UTC())} }

	cases := []struct {
		name      string
		projectID string
		userID    string
		wantErr   error
	}{
		{"outsider", "proj-1", "usr-stranger", domain.ErrUnauthorized},
		{"workspace member without project access", "proj-1", "usr-noproj", domain.ErrUnauthorized},
		{"unknown project", "proj-404", "usr-owner", domain.ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := f.svc.PushProjectActivities(ctx, tc.projectID, tc.userID, acts())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
	if len(f.repo.rows) != 0 {
		t.Fatalf("nothing may be stored on rejected pushes, got %d rows", len(f.repo.rows))
	}

	if _, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-member", acts()); err != nil {
		t.Fatalf("a project member must be able to push: %v", err)
	}
}

func TestActivityService_Push_Validation(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	now := time.Now().UTC()

	bad := func(mutate func(a *domain.ProjectActivity)) []*domain.ProjectActivity {
		a := newActivity(now)
		mutate(a)
		return []*domain.ProjectActivity{a}
	}
	tooMany := make([]*domain.ProjectActivity, domain.MaxActivitiesPerPush+1)
	for i := range tooMany {
		tooMany[i] = newActivity(now)
	}

	cases := map[string][]*domain.ProjectActivity{
		"empty batch":          {},
		"too many entries":     tooMany,
		"invalid id":           bad(func(a *domain.ProjectActivity) { a.ID = "not-a-uuid" }),
		"invalid entity type":  bad(func(a *domain.ProjectActivity) { a.EntityType = "workspace" }),
		"invalid action":       bad(func(a *domain.ProjectActivity) { a.Action = "exploded" }),
		"details too large":    bad(func(a *domain.ProjectActivity) { a.Details = strings.Repeat("x", domain.MaxActivityDetailsBytes+1) }),
		"entity name too long": bad(func(a *domain.ProjectActivity) { a.EntityName = strings.Repeat("x", domain.MaxActivityNameBytes+1) }),
	}
	for name, acts := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", acts)
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
	if len(f.repo.rows) != 0 {
		t.Fatalf("invalid batches must not store anything, got %d rows", len(f.repo.rows))
	}

	// Details exactly at the limit are accepted.
	ok := newActivity(now)
	ok.Details = strings.Repeat("x", domain.MaxActivityDetailsBytes)
	if _, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{ok}); err != nil {
		t.Fatalf("details at the limit must be accepted: %v", err)
	}
}

func TestActivityService_Push_BlockedWhenWorkspaceExpired(t *testing.T) {
	ctx := context.Background()
	past := time.Now().UTC().Add(-time.Hour)
	f := newActivityFixture(domain.WorkspaceTypePro, &past)

	_, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{newActivity(time.Now().UTC())})
	if !errors.Is(err, platformdomain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired, got %v", err)
	}
	if len(f.repo.rows) != 0 {
		t.Fatalf("nothing may be stored when expired, got %d rows", len(f.repo.rows))
	}
}

func TestActivityService_Push_TimestampHandling(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypeFree, nil)
	now := time.Now().UTC()

	future := newActivity(now.Add(48 * time.Hour))
	zero := newActivity(time.Time{})
	tooOld := newActivity(now.Add(-61 * 24 * time.Hour)) // beyond the 60 day window
	edge := newActivity(now.Add(-59*24*time.Hour - 23*time.Hour))

	accepted, _, err := f.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{future, zero, tooOld, edge})
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if len(accepted) != 4 {
		t.Fatalf("expired entries must still be acknowledged so the client stops retrying, got %d accepted", len(accepted))
	}
	if _, stored := f.repo.rows[tooOld.ID]; stored {
		t.Fatal("entry older than the Free retention window must not be stored")
	}
	if _, stored := f.repo.rows[edge.ID]; !stored {
		t.Fatal("entry inside the retention window must be stored")
	}
	if got := f.repo.rows[future.ID].OccurredAt; got.After(time.Now().UTC().Add(time.Second)) {
		t.Fatalf("future timestamps must be clamped to now, got %v", got)
	}
	if f.repo.rows[zero.ID].OccurredAt.IsZero() {
		t.Fatal("missing timestamps must default to now")
	}
}

func TestActivityService_Push_RetentionDiffersPerWorkspaceType(t *testing.T) {
	ctx := context.Background()
	tenDaysAgo := time.Now().UTC().Add(-10 * 24 * time.Hour)

	free := newActivityFixture(domain.WorkspaceTypeFree, nil)
	freeEntry := newActivity(tenDaysAgo)
	_, _, _ = free.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{freeEntry})
	if _, stored := free.repo.rows[freeEntry.ID]; !stored {
		t.Fatal("a 10 day old entry must be stored under 60-day retention")
	}

	pro := newActivityFixture(domain.WorkspaceTypePro, nil)
	proEntry := newActivity(tenDaysAgo)
	_, _, _ = pro.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{proEntry})
	if _, stored := pro.repo.rows[proEntry.ID]; !stored {
		t.Fatal("a 10 day old entry must be stored on a Pro workspace")
	}

	proOld := newActivity(time.Now().UTC().Add(-61 * 24 * time.Hour))
	_, _, _ = pro.svc.PushProjectActivities(ctx, "proj-1", "usr-owner", []*domain.ProjectActivity{proOld})
	if _, stored := pro.repo.rows[proOld.ID]; stored {
		t.Fatal("a 61 day old entry must be dropped on a Pro workspace")
	}
}

func TestActivityService_Push_IgnoresInvalidEntityID(t *testing.T) {
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	a := newActivity(time.Now().UTC())
	a.EntityType = domain.ActivityEntityCollection
	a.EntityID = "not-a-uuid"
	if _, _, err := f.svc.PushProjectActivities(context.Background(), "proj-1", "usr-owner", []*domain.ProjectActivity{a}); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if got := f.repo.rows[a.ID].EntityID; got != "" {
		t.Fatalf("non-UUID entity ids must be stored as empty, got %q", got)
	}
}

func pushN(t *testing.T, f *activityFixture, n int) []string {
	t.Helper()
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		a := newActivity(time.Now().UTC().Add(-time.Duration(n-i) * time.Second))
		if _, _, err := f.svc.PushProjectActivities(context.Background(), "proj-1", "usr-owner", []*domain.ProjectActivity{a}); err != nil {
			t.Fatalf("push failed: %v", err)
		}
		ids = append(ids, a.ID)
	}
	return ids
}

func TestActivityService_Pull_PaginatesWithCursor(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	ids := pushN(t, f, 5)

	var got []string
	cursor := ""
	pages := 0
	for {
		page, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", cursor, 2)
		if err != nil {
			t.Fatalf("pull failed: %v", err)
		}
		pages++
		for _, a := range page.Activities {
			got = append(got, a.ID)
		}
		if !page.HasMore {
			break
		}
		if page.NextCursor == "" {
			t.Fatal("has_more requires a next cursor")
		}
		cursor = page.NextCursor
		if pages > 10 {
			t.Fatal("pagination did not terminate")
		}
	}
	if pages != 3 {
		t.Fatalf("expected 3 pages for 5 entries with limit 2, got %d", pages)
	}
	if len(got) != len(ids) {
		t.Fatalf("expected %d entries, got %d", len(ids), len(got))
	}
	for i := range ids {
		if got[i] != ids[i] {
			t.Fatalf("entry %d out of order: want %s got %s", i, ids[i], got[i])
		}
	}
}

func TestActivityService_Pull_ResumesFromLastCursorWhenNewEntriesArrive(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	pushN(t, f, 2)

	first, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "", 10)
	if err != nil || len(first.Activities) != 2 || first.HasMore {
		t.Fatalf("unexpected first page: %+v err=%v", first, err)
	}

	newID := pushN(t, f, 1)[0]
	second, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", first.NextCursor, 10)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if len(second.Activities) != 1 || second.Activities[0].ID != newID {
		t.Fatalf("expected only the new entry, got %+v", second.Activities)
	}
}

func TestActivityService_Pull_EmptyPageKeepsCursor(t *testing.T) {
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	pushN(t, f, 1)
	page, _ := f.svc.PullProjectActivities(context.Background(), "proj-1", "usr-owner", "", 10)
	again, err := f.svc.PullProjectActivities(context.Background(), "proj-1", "usr-owner", page.NextCursor, 10)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if len(again.Activities) != 0 || again.HasMore || again.NextCursor != page.NextCursor {
		t.Fatalf("an empty page must keep the cursor, got %+v", again)
	}
}

func TestActivityService_Pull_LimitIsClamped(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	pushN(t, f, 3)

	for _, limit := range []int{0, -5, 100000} {
		page, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "", limit)
		if err != nil || len(page.Activities) != 3 {
			t.Fatalf("limit %d: expected 3 entries, got %+v err=%v", limit, page, err)
		}
	}
}

func TestActivityService_Pull_AccessAndCursorValidation(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	pushN(t, f, 1)

	if _, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-stranger", "", 10); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("outsiders must be rejected, got %v", err)
	}
	if _, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-noproj", "", 10); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("members without project access must be rejected, got %v", err)
	}
	if _, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "%%%not-a-cursor", 10); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("malformed cursors must be rejected, got %v", err)
	}
	if _, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-member", "", 10); err != nil {
		t.Fatalf("project members must be able to pull: %v", err)
	}
}

func TestActivityService_Pull_HidesEntriesBeyondRetention(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)

	// Insert directly so the entry bypasses the push-time window, as a purge that has not run yet would leave it.
	old := newActivity(time.Now().UTC().Add(-30 * 24 * time.Hour))
	old.ProjectID, old.WorkspaceID, old.ActorID, old.ActorName = "proj-1", "ws-1", "usr-owner", "O"
	_ = f.repo.InsertProjectActivities(ctx, []*domain.ProjectActivity{old})

	page, _ := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "", 10)
	if len(page.Activities) != 1 {
		t.Fatalf("a 30 day old entry is visible on Pro, got %d", len(page.Activities))
	}

	// 60-day retention applies uniformly regardless of workspace type.
	ws, _ := f.wsRepo.GetWorkspaceByID(ctx, "ws-1")
	ws.Type = domain.WorkspaceTypeFree
	page, _ = f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "", 10)
	if len(page.Activities) != 1 {
		t.Fatalf("a 30 day old entry must still be visible under 60-day retention, got %d", len(page.Activities))
	}
}

func TestActivityService_Pull_StillWorksWhenWorkspaceExpired(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)
	pushN(t, f, 2)

	past := time.Now().UTC().Add(-time.Hour)
	ws, _ := f.wsRepo.GetWorkspaceByID(ctx, "ws-1")
	ws.SubscriptionEndAt = &past

	page, err := f.svc.PullProjectActivities(ctx, "proj-1", "usr-owner", "", 10)
	if err != nil || len(page.Activities) != 2 {
		t.Fatalf("history must stay readable while read-only, got %+v err=%v", page, err)
	}
}

func TestActivityCursor_RoundTrip(t *testing.T) {
	want := domain.ActivityCursor{CreatedAt: time.Date(2026, 9, 1, 10, 11, 12, 123456000, time.UTC), ID: uuid.NewString()}
	got, err := service.DecodeActivityCursor(service.EncodeActivityCursor(want))
	if err != nil || got == nil {
		t.Fatalf("decode failed: %v", err)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("round trip mismatch: want %+v got %+v", want, got)
	}

	if c, err := service.DecodeActivityCursor(""); c != nil || err != nil {
		t.Fatalf("an empty cursor means start: got %v, %v", c, err)
	}
	for _, bad := range []string{"%%%", "bm9waXBl", service.EncodeActivityCursor(domain.ActivityCursor{CreatedAt: time.Now(), ID: "not-uuid"})} {
		if _, err := service.DecodeActivityCursor(bad); err == nil {
			t.Fatalf("expected an error for cursor %q", bad)
		}
	}
}

func TestActivityService_Purge(t *testing.T) {
	ctx := context.Background()
	f := newActivityFixture(domain.WorkspaceTypePro, nil)

	if _, err := f.svc.PurgeExpiredActivities(ctx); err != nil {
		t.Fatalf("purge failed: %v", err)
	}
	if _, err := f.svc.PurgeWorkspaceActivities(ctx, "ws-1"); err != nil {
		t.Fatalf("workspace purge failed: %v", err)
	}
	if _, err := f.svc.PurgeWorkspaceActivities(ctx, "  "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank workspace id must be rejected, got %v", err)
	}
	if len(f.repo.purgeArgs) != 2 || f.repo.purgeArgs[0] != "" || f.repo.purgeArgs[1] != "ws-1" {
		t.Fatalf("unexpected purge scopes: %v", f.repo.purgeArgs)
	}
}
