package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
)

// setupReadOnlyFixture creates a workspace with one project, an owner, and a project member.
func setupReadOnlyFixture(t *testing.T, wsType domain.WorkspaceType, endsAt *time.Time) (ports.ProjectService, string, string) {
	t.Helper()
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	svc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{
		ID:                "ws-1",
		Name:              "WS",
		Type:              wsType,
		Status:            domain.WorkspaceStatusActive,
		SubscriptionEndAt: endsAt,
	})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner",
		Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive,
	})
	_ = projectRepo.CreateProject(ctx, &domain.Project{
		ID: "proj-1", WorkspaceID: "ws-1", Name: "P", Status: domain.ProjectStatusActive,
	})
	return svc, "proj-1", "usr-owner"
}

func timePtr(t time.Time) *time.Time { return &t }

func TestProjectService_ExpiredWorkspace_BlocksWrites(t *testing.T) {
	ctx := context.Background()
	expired := timePtr(time.Now().UTC().Add(-time.Hour))
	svc, projectID, userID := setupReadOnlyFixture(t, domain.WorkspaceTypePro, expired)

	writes := map[string]func() error{
		"UpsertEnvironment": func() error {
			_, err := svc.UpsertEnvironment(ctx, projectID, userID, &domain.Environment{Name: "e"})
			return err
		},
		"DeleteEnvironment": func() error {
			return svc.DeleteEnvironment(ctx, projectID, "0192f0c0-0000-7000-8000-000000000001", userID)
		},
		"SyncEnvironments": func() error {
			_, err := svc.SyncEnvironments(ctx, projectID, userID, nil)
			return err
		},
		"UpsertFolder": func() error {
			_, err := svc.UpsertFolder(ctx, projectID, userID, &domain.Folder{Name: "f"})
			return err
		},
		"DeleteFolder": func() error {
			return svc.DeleteFolder(ctx, projectID, "0192f0c0-0000-7000-8000-000000000002", userID)
		},
		"SyncFolders": func() error {
			_, err := svc.SyncFolders(ctx, projectID, userID, nil)
			return err
		},
		"UpsertRequest": func() error {
			_, err := svc.UpsertRequest(ctx, projectID, userID, &domain.Request{Name: "r", Type: "rest"})
			return err
		},
		"DeleteRequest": func() error {
			return svc.DeleteRequest(ctx, projectID, "0192f0c0-0000-7000-8000-000000000003", userID)
		},
		"SyncRequests": func() error {
			_, err := svc.SyncRequests(ctx, projectID, userID, nil)
			return err
		},
		"UpdateProject": func() error {
			_, err := svc.UpdateProject(ctx, projectID, userID, "new", "")
			return err
		},
		"DeleteProject": func() error {
			return svc.DeleteProject(ctx, projectID, userID)
		},
		"CreateProject": func() error {
			_, err := svc.CreateProject(ctx, "ws-1", userID, "another", "")
			return err
		},
		"SetUserProjectAccess": func() error {
			_, err := svc.SetUserProjectAccess(ctx, "ws-1", userID, "usr-other", nil)
			return err
		},
		"SetProjectMembers": func() error {
			_, err := svc.SetProjectMembers(ctx, "ws-1", projectID, userID, nil)
			return err
		},
	}

	for name, call := range writes {
		t.Run(name, func(t *testing.T) {
			err := call()
			if !errors.Is(err, domain.ErrWorkspaceExpired) {
				t.Fatalf("expected ErrWorkspaceExpired, got %v", err)
			}
		})
	}
}

func TestProjectService_ExpiredWorkspace_AllowsReads(t *testing.T) {
	ctx := context.Background()
	expired := timePtr(time.Now().UTC().Add(-time.Hour))
	svc, projectID, userID := setupReadOnlyFixture(t, domain.WorkspaceTypePro, expired)

	if _, err := svc.PullEnvironments(ctx, projectID, userID); err != nil {
		t.Fatalf("PullEnvironments should work when expired: %v", err)
	}
	if _, err := svc.PullFolders(ctx, projectID, userID); err != nil {
		t.Fatalf("PullFolders should work when expired: %v", err)
	}
	if _, err := svc.PullRequests(ctx, projectID, userID); err != nil {
		t.Fatalf("PullRequests should work when expired: %v", err)
	}
	if _, err := svc.GetProjectWorkspaceID(ctx, projectID, userID); err != nil {
		t.Fatalf("GetProjectWorkspaceID should work when expired: %v", err)
	}
}

func TestProjectService_ActiveAndFreeWorkspace_AllowWrites(t *testing.T) {
	ctx := context.Background()
	future := timePtr(time.Now().UTC().Add(24 * time.Hour))
	past := timePtr(time.Now().UTC().Add(-24 * time.Hour))

	cases := map[string]struct {
		wsType domain.WorkspaceType
		endsAt *time.Time
	}{
		"pro active":            {domain.WorkspaceTypePro, future},
		"free ignores end date": {domain.WorkspaceTypeFree, past},
		"pro without end date":  {domain.WorkspaceTypePro, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, projectID, userID := setupReadOnlyFixture(t, tc.wsType, tc.endsAt)
			if _, err := svc.UpsertFolder(ctx, projectID, userID, &domain.Folder{Name: "f"}); err != nil {
				t.Fatalf("expected write to succeed, got %v", err)
			}
		})
	}
}

func TestProjectService_ExpiredWorkspace_BecomesWritableAfterRenewal(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	svc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{
		ID: "ws-1", Type: domain.WorkspaceTypePro, Status: domain.WorkspaceStatusActive,
		SubscriptionEndAt: timePtr(time.Now().UTC().Add(-time.Hour)),
	})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner",
		Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive,
	})
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "proj-1", WorkspaceID: "ws-1", Name: "P", Status: domain.ProjectStatusActive})

	if _, err := svc.UpsertFolder(ctx, "proj-1", "usr-owner", &domain.Folder{Name: "f"}); !errors.Is(err, domain.ErrWorkspaceExpired) {
		t.Fatalf("expected expired error before renewal, got %v", err)
	}

	ws, _ := wsRepo.GetWorkspaceByID(ctx, "ws-1")
	ws.SubscriptionEndAt = timePtr(time.Now().UTC().Add(30 * 24 * time.Hour))
	_ = wsRepo.UpdateWorkspace(ctx, ws)

	if _, err := svc.UpsertFolder(ctx, "proj-1", "usr-owner", &domain.Folder{Name: "f"}); err != nil {
		t.Fatalf("expected write to succeed after renewal, got %v", err)
	}
}
