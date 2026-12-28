package grpc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	kodaapiports "github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	kodaapiv1 "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	kodadbv1 "github.com/kodahq-cloud/proto/gen/go/koda-db/v1"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxSettingKeyLen    = 255
	syncUpsertBatchSize = 200
	pullSyncPageLimit   = 500
)

func prefetchOwnedIDs(ctx context.Context, tx *sqlx.Tx, table, userID string, ids []string) (map[string]struct{}, error) {
	owned := make(map[string]struct{})
	if len(ids) == 0 {
		return owned, nil
	}
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return owned, nil
	}

	rows, err := tx.QueryContext(ctx,
		fmt.Sprintf(`SELECT id FROM %s WHERE user_id = $1 AND id = ANY($2)`, table),
		userID, pq.Array(uniq),
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		owned[id] = struct{}{}
	}
	return owned, rows.Err()
}

func buildValuesPlaceholders(rowCount, colCount int) string {
	var b strings.Builder
	b.Grow(rowCount * (colCount*4 + 4))
	arg := 1
	for r := 0; r < rowCount; r++ {
		if r > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('(')
		for c := 0; c < colCount; c++ {
			if c > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "$%d", arg)
			arg++
		}
		b.WriteByte(')')
	}
	return b.String()
}

// SyncHandler implements koda_db.v1.KodaDBSyncServiceServer for E2E encrypted DB config sync.
type SyncHandler struct {
	kodadbv1.UnimplementedKodaDBSyncServiceServer
	db       *sqlx.DB
	userRepo platformports.UserRepository
	eventBus kodaapiports.EventBus
}

func NewSyncHandler(db *sqlx.DB, userRepo platformports.UserRepository, eventBus kodaapiports.EventBus) *SyncHandler {
	return &SyncHandler{db: db, userRepo: userRepo, eventBus: eventBus}
}

func (h *SyncHandler) publishDBSyncEvent(ctx context.Context, userID string, revision int64) {
	if h.eventBus == nil || h.db == nil || strings.TrimSpace(userID) == "" {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	rows, err := h.db.QueryContext(pubCtx, `
		SELECT wu.workspace_id
		FROM api.workspace_users wu
		JOIN api.workspaces w ON w.id = wu.workspace_id
		WHERE wu.user_id = $1
		  AND wu.status = 'active'
		  AND w.deleted_at IS NULL
	`, userID)
	if err != nil {
		return
	}
	defer rows.Close()

	now := time.Now().UTC().Unix()
	for rows.Next() {
		var wsID string
		if scanErr := rows.Scan(&wsID); scanErr != nil || wsID == "" {
			continue
		}
		_ = h.eventBus.PublishWorkspaceEvent(pubCtx, wsID, &kodaapiv1.WorkspaceEvent{
			EventId:     uuid.NewString(),
			Type:        kodaapiv1.EventType_EVENT_TYPE_WORKSPACE_UPDATED,
			WorkspaceId: wsID,
			UserId:      userID,
			PayloadJson: `{"source":"koda-db"}`,
			Timestamp:   now,
		})
	}
}

func RegisterServices(s *grpc.Server, handler *SyncHandler) {
	if handler != nil {
		kodadbv1.RegisterKodaDBSyncServiceServer(s, handler)
	}
}

func (h *SyncHandler) requireActiveProUser(ctx context.Context) (string, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return "", err
	}
	if h.userRepo != nil {
		user, err := h.userRepo.FindByID(ctx, userID)
		if err != nil {
			return "", status.Errorf(codes.Internal, "failed to load user: %v", err)
		}
		if err := user.EnsureProActive(); err != nil {
			if errors.Is(err, domain.ErrUserSubscriptionExpired) {
				return "", status.Errorf(codes.PermissionDenied, "pro subscription expired")
			}
			return "", status.Errorf(codes.PermissionDenied, "pro subscription required for cloud sync")
		}
	}
	return userID, nil
}

func requireUserID(ctx context.Context) (string, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || strings.TrimSpace(payload.UserID) == "" {
		return "", status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	return payload.UserID, nil
}

func parseOptionalUUID(raw, field string) (sql.NullString, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return sql.NullString{}, nil
	}
	parsed, err := uuid.Parse(v)
	if err != nil {
		return sql.NullString{}, status.Errorf(codes.InvalidArgument, "invalid %s: must be a valid UUID", field)
	}
	return sql.NullString{String: parsed.String(), Valid: true}, nil
}

func parseRequiredUUID(raw, field string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", status.Errorf(codes.InvalidArgument, "%s is required", field)
	}
	parsed, err := uuid.Parse(v)
	if err != nil {
		return "", status.Errorf(codes.InvalidArgument, "invalid %s: must be a valid UUID", field)
	}
	return parsed.String(), nil
}

func parseTimestampOrDefault(raw string, fallback time.Time) time.Time {
	v := strings.TrimSpace(raw)
	if v == "" {
		return fallback
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC()
	}
	return fallback
}

func parseOptionalTimestamp(raw string) sql.NullTime {
	v := strings.TrimSpace(raw)
	if v == "" {
		return sql.NullTime{}
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return sql.NullTime{Time: t.UTC(), Valid: true}
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return sql.NullTime{Time: t.UTC(), Valid: true}
	}
	return sql.NullTime{}
}

func formatNullTime(nt sql.NullTime) string {
	if !nt.Valid {
		return ""
	}
	return nt.Time.UTC().Format(time.RFC3339)
}

func (h *SyncHandler) PushConfig(ctx context.Context, req *kodadbv1.PushConfigRequest) (*kodadbv1.PushConfigResponse, error) {
	userID, err := h.requireActiveProUser(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	var revision int64
	var updatedAt time.Time
	err = h.db.QueryRowContext(ctx, `
		INSERT INTO db.sync_config (user_id, encrypted_payload, revision, updated_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (user_id) DO UPDATE SET
			encrypted_payload = EXCLUDED.encrypted_payload,
			revision = db.sync_config.revision + 1,
			updated_at = EXCLUDED.updated_at
		RETURNING revision, updated_at
	`, userID, req.GetEncryptedPayload(), now).Scan(&revision, &updatedAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save sync config: %v", err)
	}

	go h.publishDBSyncEvent(ctx, userID, revision)

	return &kodadbv1.PushConfigResponse{
		Revision:  revision,
		UpdatedAt: updatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (h *SyncHandler) PullConfig(ctx context.Context, _ *kodadbv1.PullConfigRequest) (*kodadbv1.PullConfigResponse, error) {
	userID, err := h.requireActiveProUser(ctx)
	if err != nil {
		return nil, err
	}

	var encPayload string
	var revision int64
	var updatedAt time.Time
	err = h.db.QueryRowContext(ctx, `
		SELECT encrypted_payload, revision, updated_at
		FROM db.sync_config
		WHERE user_id = $1
	`, userID).Scan(&encPayload, &revision, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &kodadbv1.PullConfigResponse{}, nil
		}
		return nil, status.Errorf(codes.Internal, "failed to load sync config: %v", err)
	}

	return &kodadbv1.PullConfigResponse{
		EncryptedPayload: encPayload,
		Revision:         revision,
		UpdatedAt:        updatedAt.UTC().Format(time.RFC3339),
	}, nil
}

type validatedFolder struct {
	id               string
	parentID         sql.NullString
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedConnection struct {
	id               string
	folderID         sql.NullString
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedWorksheet struct {
	id               string
	connectionID     sql.NullString
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedSimpleEntity struct {
	id               string
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedSetting struct {
	key              string
	encryptedPayload string
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedVaultTable struct {
	id               string
	connectionID     sql.NullString
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

type validatedVaultEntry struct {
	id               string
	connectionID     sql.NullString
	tableID          sql.NullString
	encryptedPayload string
	createdAt        time.Time
	updatedAt        time.Time
	deletedAt        sql.NullTime
}

func validatePushSyncRequest(req *kodadbv1.PushSyncRequest, now time.Time) (
	folders []validatedFolder,
	conns []validatedConnection,
	worksheets []validatedWorksheet,
	workspaces []validatedSimpleEntity,
	snippets []validatedSimpleEntity,
	settings []validatedSetting,
	vaultTables []validatedVaultTable,
	vaultEntries []validatedVaultEntry,
	err error,
) {
	for _, f := range req.GetConnectionFolders() {
		id, e := parseRequiredUUID(f.GetId(), "connection_folders.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		parentID, e := parseOptionalUUID(f.GetParentId(), "connection_folders.parent_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		if parentID.Valid && parentID.String == id {
			return nil, nil, nil, nil, nil, nil, nil, nil, status.Errorf(codes.InvalidArgument, "connection_folders.parent_id cannot reference itself")
		}
		folders = append(folders, validatedFolder{
			id:               id,
			parentID:         parentID,
			encryptedPayload: f.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(f.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(f.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(f.GetDeletedAt()),
		})
	}

	for _, c := range req.GetConnections() {
		id, e := parseRequiredUUID(c.GetId(), "connections.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		folderID, e := parseOptionalUUID(c.GetFolderId(), "connections.folder_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		conns = append(conns, validatedConnection{
			id:               id,
			folderID:         folderID,
			encryptedPayload: c.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(c.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(c.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(c.GetDeletedAt()),
		})
	}

	for _, w := range req.GetWorksheets() {
		id, e := parseRequiredUUID(w.GetId(), "worksheets.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		connID, e := parseOptionalUUID(w.GetConnectionId(), "worksheets.connection_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		worksheets = append(worksheets, validatedWorksheet{
			id:               id,
			connectionID:     connID,
			encryptedPayload: w.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(w.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(w.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(w.GetDeletedAt()),
		})
	}

	for _, ws := range req.GetWorkspaces() {
		id, e := parseRequiredUUID(ws.GetId(), "workspaces.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		workspaces = append(workspaces, validatedSimpleEntity{
			id:               id,
			encryptedPayload: ws.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(ws.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(ws.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(ws.GetDeletedAt()),
		})
	}

	for _, sn := range req.GetQuerySnippets() {
		id, e := parseRequiredUUID(sn.GetId(), "query_snippets.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		snippets = append(snippets, validatedSimpleEntity{
			id:               id,
			encryptedPayload: sn.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(sn.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(sn.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(sn.GetDeletedAt()),
		})
	}

	for _, st := range req.GetSettings() {
		key := strings.TrimSpace(st.GetKey())
		if key == "" {
			return nil, nil, nil, nil, nil, nil, nil, nil, status.Errorf(codes.InvalidArgument, "settings.key is required")
		}
		if len(key) > maxSettingKeyLen {
			return nil, nil, nil, nil, nil, nil, nil, nil, status.Errorf(codes.InvalidArgument, "settings.key exceeds %d characters", maxSettingKeyLen)
		}
		settings = append(settings, validatedSetting{
			key:              key,
			encryptedPayload: st.GetEncryptedPayload(),
			updatedAt:        parseTimestampOrDefault(st.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(st.GetDeletedAt()),
		})
	}

	for _, vt := range req.GetVaultTables() {
		id, e := parseRequiredUUID(vt.GetId(), "vault_tables.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		connID, e := parseOptionalUUID(vt.GetConnectionId(), "vault_tables.connection_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		vaultTables = append(vaultTables, validatedVaultTable{
			id:               id,
			connectionID:     connID,
			encryptedPayload: vt.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(vt.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(vt.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(vt.GetDeletedAt()),
		})
	}

	for _, ve := range req.GetVaultEntries() {
		id, e := parseRequiredUUID(ve.GetId(), "vault_entries.id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		connID, e := parseOptionalUUID(ve.GetConnectionId(), "vault_entries.connection_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		tableID, e := parseOptionalUUID(ve.GetTableId(), "vault_entries.table_id")
		if e != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, e
		}
		vaultEntries = append(vaultEntries, validatedVaultEntry{
			id:               id,
			connectionID:     connID,
			tableID:          tableID,
			encryptedPayload: ve.GetEncryptedPayload(),
			createdAt:        parseTimestampOrDefault(ve.GetCreatedAt(), now),
			updatedAt:        parseTimestampOrDefault(ve.GetUpdatedAt(), now),
			deletedAt:        parseOptionalTimestamp(ve.GetDeletedAt()),
		})
	}

	return folders, conns, worksheets, workspaces, snippets, settings, vaultTables, vaultEntries, nil
}

func (h *SyncHandler) PushSync(ctx context.Context, req *kodadbv1.PushSyncRequest) (*kodadbv1.PushSyncResponse, error) {
	userID, err := h.requireActiveProUser(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	folders, conns, worksheets, workspaces, snippets, settings, vaultTables, vaultEntries, err := validatePushSyncRequest(req, now)
	if err != nil {
		return nil, err
	}

	totalItems := len(folders) + len(conns) + len(worksheets) + len(workspaces) + len(snippets) + len(settings) + len(vaultTables) + len(vaultEntries)
	if totalItems == 0 {
		var rev int64
		var updatedAt time.Time
		qErr := h.db.QueryRowContext(ctx, `
			SELECT revision, updated_at FROM db.sync_state WHERE user_id = $1
		`, userID).Scan(&rev, &updatedAt)
		if qErr != nil {
			if errors.Is(qErr, sql.ErrNoRows) {
				return &kodadbv1.PushSyncResponse{}, nil
			}
			return nil, status.Errorf(codes.Internal, "failed to load sync state: %v", qErr)
		}
		return &kodadbv1.PushSyncResponse{
			Revision:  rev,
			UpdatedAt: updatedAt.UTC().Format(time.RFC3339),
		}, nil
	}

	tx, err := h.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to start sync transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var revision int64
	var updatedAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO db.sync_state (user_id, revision, updated_at)
		VALUES ($1, 1, $2)
		ON CONFLICT (user_id) DO UPDATE SET
			revision = db.sync_state.revision + 1,
			updated_at = EXCLUDED.updated_at
		RETURNING revision, updated_at
	`, userID, now).Scan(&revision, &updatedAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update sync state: %v", err)
	}

	// Deduplicate entities by ID/key (last-wins) so multi-row ON CONFLICT DO UPDATE never collides.
	dedupeFolders := make(map[string]int, len(folders))
	for _, f := range folders {
		if idx, ok := dedupeFolders[f.id]; ok {
			folders[idx] = f
		} else {
			dedupeFolders[f.id] = len(dedupeFolders)
			folders[dedupeFolders[f.id]] = f
		}
	}
	folders = folders[:len(dedupeFolders)]

	dedupeConns := make(map[string]int, len(conns))
	for _, c := range conns {
		if idx, ok := dedupeConns[c.id]; ok {
			conns[idx] = c
		} else {
			dedupeConns[c.id] = len(dedupeConns)
			conns[dedupeConns[c.id]] = c
		}
	}
	conns = conns[:len(dedupeConns)]

	dedupeWorksheets := make(map[string]int, len(worksheets))
	for _, w := range worksheets {
		if idx, ok := dedupeWorksheets[w.id]; ok {
			worksheets[idx] = w
		} else {
			dedupeWorksheets[w.id] = len(dedupeWorksheets)
			worksheets[dedupeWorksheets[w.id]] = w
		}
	}
	worksheets = worksheets[:len(dedupeWorksheets)]

	dedupeWorkspaces := make(map[string]int, len(workspaces))
	for _, ws := range workspaces {
		if idx, ok := dedupeWorkspaces[ws.id]; ok {
			workspaces[idx] = ws
		} else {
			dedupeWorkspaces[ws.id] = len(dedupeWorkspaces)
			workspaces[dedupeWorkspaces[ws.id]] = ws
		}
	}
	workspaces = workspaces[:len(dedupeWorkspaces)]

	dedupeSnippets := make(map[string]int, len(snippets))
	for _, sn := range snippets {
		if idx, ok := dedupeSnippets[sn.id]; ok {
			snippets[idx] = sn
		} else {
			dedupeSnippets[sn.id] = len(dedupeSnippets)
			snippets[dedupeSnippets[sn.id]] = sn
		}
	}
	snippets = snippets[:len(dedupeSnippets)]

	dedupeSettings := make(map[string]int, len(settings))
	for _, st := range settings {
		if idx, ok := dedupeSettings[st.key]; ok {
			settings[idx] = st
		} else {
			dedupeSettings[st.key] = len(dedupeSettings)
			settings[dedupeSettings[st.key]] = st
		}
	}
	settings = settings[:len(dedupeSettings)]

	dedupeVaultTables := make(map[string]int, len(vaultTables))
	for _, vt := range vaultTables {
		if idx, ok := dedupeVaultTables[vt.id]; ok {
			vaultTables[idx] = vt
		} else {
			dedupeVaultTables[vt.id] = len(dedupeVaultTables)
			vaultTables[dedupeVaultTables[vt.id]] = vt
		}
	}
	vaultTables = vaultTables[:len(dedupeVaultTables)]

	dedupeVaultEntries := make(map[string]int, len(vaultEntries))
	for _, ve := range vaultEntries {
		if idx, ok := dedupeVaultEntries[ve.id]; ok {
			vaultEntries[idx] = ve
		} else {
			dedupeVaultEntries[ve.id] = len(dedupeVaultEntries)
			vaultEntries[dedupeVaultEntries[ve.id]] = ve
		}
	}
	vaultEntries = vaultEntries[:len(dedupeVaultEntries)]

	// Prefetch all referenced FK IDs in 3 bulk queries instead of N+1 per-row checks.
	var refFolderIDs []string
	for _, f := range folders {
		if f.parentID.Valid {
			refFolderIDs = append(refFolderIDs, f.parentID.String)
		}
	}
	for _, c := range conns {
		if c.folderID.Valid {
			refFolderIDs = append(refFolderIDs, c.folderID.String)
		}
	}
	ownedFolderIDs, err := prefetchOwnedIDs(ctx, tx, "db.connection_folders", userID, refFolderIDs)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to verify folder ownership: %v", err)
	}

	var refConnIDs []string
	for _, w := range worksheets {
		if w.connectionID.Valid {
			refConnIDs = append(refConnIDs, w.connectionID.String)
		}
	}
	for _, vt := range vaultTables {
		if vt.connectionID.Valid {
			refConnIDs = append(refConnIDs, vt.connectionID.String)
		}
	}
	for _, ve := range vaultEntries {
		if ve.connectionID.Valid {
			refConnIDs = append(refConnIDs, ve.connectionID.String)
		}
	}
	ownedConnIDs, err := prefetchOwnedIDs(ctx, tx, "db.connections", userID, refConnIDs)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to verify connection ownership: %v", err)
	}

	var refVaultTableIDs []string
	for _, ve := range vaultEntries {
		if ve.tableID.Valid {
			refVaultTableIDs = append(refVaultTableIDs, ve.tableID.String)
		}
	}
	ownedVaultTableIDs, err := prefetchOwnedIDs(ctx, tx, "db.vault_tables", userID, refVaultTableIDs)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to verify vault table ownership: %v", err)
	}

	// Upsert folders first so nested parent_id and connection folder_id references resolve cleanly.
	batchFolderIDs := make(map[string]struct{}, len(folders))
	for _, f := range folders {
		batchFolderIDs[f.id] = struct{}{}
	}
	for i := range folders {
		if folders[i].parentID.Valid {
			pid := folders[i].parentID.String
			_, inDB := ownedFolderIDs[pid]
			_, inBatch := batchFolderIDs[pid]
			if !inDB && !inBatch {
				folders[i].parentID = sql.NullString{}
			}
		}
	}
	for start := 0; start < len(folders); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(folders) {
			end = len(folders)
		}
		chunk := folders[start:end]
		args := make([]any, 0, len(chunk)*8)
		for _, f := range chunk {
			args = append(args, f.id, userID, f.parentID, f.encryptedPayload, revision, f.createdAt, f.updatedAt, f.deletedAt)
		}
		q := `INSERT INTO db.connection_folders (id, user_id, parent_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 8) + `
			ON CONFLICT (id) DO UPDATE SET
				parent_id = EXCLUDED.parent_id,
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.connection_folders.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert connection folders: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "connection folder id belongs to another user")
		}
	}
	for _, f := range folders {
		ownedFolderIDs[f.id] = struct{}{}
	}

	for i := range conns {
		if conns[i].folderID.Valid {
			if _, ok := ownedFolderIDs[conns[i].folderID.String]; !ok {
				conns[i].folderID = sql.NullString{}
			}
		}
	}
	for start := 0; start < len(conns); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(conns) {
			end = len(conns)
		}
		chunk := conns[start:end]
		args := make([]any, 0, len(chunk)*8)
		for _, c := range chunk {
			args = append(args, c.id, userID, c.folderID, c.encryptedPayload, revision, c.createdAt, c.updatedAt, c.deletedAt)
		}
		q := `INSERT INTO db.connections (id, user_id, folder_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 8) + `
			ON CONFLICT (id) DO UPDATE SET
				folder_id = EXCLUDED.folder_id,
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.connections.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert connections: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "connection id belongs to another user")
		}
	}
	for _, c := range conns {
		ownedConnIDs[c.id] = struct{}{}
	}

	for i := range worksheets {
		if worksheets[i].connectionID.Valid {
			if _, ok := ownedConnIDs[worksheets[i].connectionID.String]; !ok {
				worksheets[i].connectionID = sql.NullString{}
			}
		}
	}
	for start := 0; start < len(worksheets); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(worksheets) {
			end = len(worksheets)
		}
		chunk := worksheets[start:end]
		args := make([]any, 0, len(chunk)*8)
		for _, w := range chunk {
			args = append(args, w.id, userID, w.connectionID, w.encryptedPayload, revision, w.createdAt, w.updatedAt, w.deletedAt)
		}
		q := `INSERT INTO db.worksheets (id, user_id, connection_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 8) + `
			ON CONFLICT (id) DO UPDATE SET
				connection_id = EXCLUDED.connection_id,
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.worksheets.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert worksheets: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "worksheet id belongs to another user")
		}
	}

	for start := 0; start < len(workspaces); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(workspaces) {
			end = len(workspaces)
		}
		chunk := workspaces[start:end]
		args := make([]any, 0, len(chunk)*7)
		for _, ws := range chunk {
			args = append(args, ws.id, userID, ws.encryptedPayload, revision, ws.createdAt, ws.updatedAt, ws.deletedAt)
		}
		q := `INSERT INTO db.workspaces (id, user_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 7) + `
			ON CONFLICT (id) DO UPDATE SET
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.workspaces.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert workspaces: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "workspace id belongs to another user")
		}
	}

	for start := 0; start < len(snippets); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(snippets) {
			end = len(snippets)
		}
		chunk := snippets[start:end]
		args := make([]any, 0, len(chunk)*7)
		for _, sn := range chunk {
			args = append(args, sn.id, userID, sn.encryptedPayload, revision, sn.createdAt, sn.updatedAt, sn.deletedAt)
		}
		q := `INSERT INTO db.query_snippets (id, user_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 7) + `
			ON CONFLICT (id) DO UPDATE SET
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.query_snippets.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert query snippets: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "query snippet id belongs to another user")
		}
	}

	for start := 0; start < len(settings); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(settings) {
			end = len(settings)
		}
		chunk := settings[start:end]
		args := make([]any, 0, len(chunk)*6)
		for _, st := range chunk {
			args = append(args, userID, st.key, st.encryptedPayload, revision, st.updatedAt, st.deletedAt)
		}
		q := `INSERT INTO db.settings (user_id, key, encrypted_payload, revision, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 6) + `
			ON CONFLICT (user_id, key) DO UPDATE SET
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at`
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert settings: %v", err)
		}
	}

	for i := range vaultTables {
		if vaultTables[i].connectionID.Valid {
			if _, ok := ownedConnIDs[vaultTables[i].connectionID.String]; !ok {
				vaultTables[i].connectionID = sql.NullString{}
			}
		}
	}
	for start := 0; start < len(vaultTables); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(vaultTables) {
			end = len(vaultTables)
		}
		chunk := vaultTables[start:end]
		args := make([]any, 0, len(chunk)*8)
		for _, vt := range chunk {
			args = append(args, vt.id, userID, vt.connectionID, vt.encryptedPayload, revision, vt.createdAt, vt.updatedAt, vt.deletedAt)
		}
		q := `INSERT INTO db.vault_tables (id, user_id, connection_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 8) + `
			ON CONFLICT (id) DO UPDATE SET
				connection_id = EXCLUDED.connection_id,
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.vault_tables.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert vault tables: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "vault table id belongs to another user")
		}
	}
	for _, vt := range vaultTables {
		ownedVaultTableIDs[vt.id] = struct{}{}
	}

	for i := range vaultEntries {
		if vaultEntries[i].connectionID.Valid {
			if _, ok := ownedConnIDs[vaultEntries[i].connectionID.String]; !ok {
				vaultEntries[i].connectionID = sql.NullString{}
			}
		}
		if vaultEntries[i].tableID.Valid {
			if _, ok := ownedVaultTableIDs[vaultEntries[i].tableID.String]; !ok {
				vaultEntries[i].tableID = sql.NullString{}
			}
		}
	}
	for start := 0; start < len(vaultEntries); start += syncUpsertBatchSize {
		end := start + syncUpsertBatchSize
		if end > len(vaultEntries) {
			end = len(vaultEntries)
		}
		chunk := vaultEntries[start:end]
		args := make([]any, 0, len(chunk)*9)
		for _, ve := range chunk {
			args = append(args, ve.id, userID, ve.connectionID, ve.tableID, ve.encryptedPayload, revision, ve.createdAt, ve.updatedAt, ve.deletedAt)
		}
		q := `INSERT INTO db.vault_entries (id, user_id, connection_id, table_id, encrypted_payload, revision, created_at, updated_at, deleted_at) VALUES ` +
			buildValuesPlaceholders(len(chunk), 9) + `
			ON CONFLICT (id) DO UPDATE SET
				connection_id = EXCLUDED.connection_id,
				table_id = EXCLUDED.table_id,
				encrypted_payload = EXCLUDED.encrypted_payload,
				revision = EXCLUDED.revision,
				updated_at = EXCLUDED.updated_at,
				deleted_at = EXCLUDED.deleted_at
			WHERE db.vault_entries.user_id = EXCLUDED.user_id`
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to upsert vault entries: %v", err)
		}
		if affected, _ := res.RowsAffected(); affected < int64(len(chunk)) {
			return nil, status.Errorf(codes.PermissionDenied, "vault entry id belongs to another user")
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to commit sync transaction: %v", err)
	}

	go h.publishDBSyncEvent(ctx, userID, revision)

	return &kodadbv1.PushSyncResponse{
		Revision:  revision,
		UpdatedAt: updatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (h *SyncHandler) PullSync(ctx context.Context, req *kodadbv1.PullSyncRequest) (*kodadbv1.PullSyncResponse, error) {
	userID, err := h.requireActiveProUser(ctx)
	if err != nil {
		return nil, err
	}
	sinceRev := req.GetSinceRevision()
	if sinceRev < 0 {
		return nil, status.Errorf(codes.InvalidArgument, "since_revision must be >= 0")
	}

	var currentRev int64
	var updatedAt time.Time
	err = h.db.QueryRowContext(ctx, `
		SELECT revision, updated_at
		FROM db.sync_state
		WHERE user_id = $1
	`, userID).Scan(&currentRev, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &kodadbv1.PullSyncResponse{}, nil
		}
		return nil, status.Errorf(codes.Internal, "failed to load sync state: %v", err)
	}

	resp := &kodadbv1.PullSyncResponse{
		Revision:  currentRev,
		UpdatedAt: updatedAt.UTC().Format(time.RFC3339),
	}
	if sinceRev >= currentRev {
		return resp, nil
	}

	// Fetch at most pullSyncPageLimit+1 rows per table to bound RAM and payload size.
	const fetchLimit = pullSyncPageLimit + 1
	hasOverflow := false
	safeCutoff := currentRev
	trackOverflow := func(n int, revAt func(int) int64) {
		if n <= pullSyncPageLimit {
			return
		}
		lastRev := revAt(pullSyncPageLimit - 1)
		if lastRev < safeCutoff {
			safeCutoff = lastRev
			hasOverflow = true
		} else if !hasOverflow {
			hasOverflow = true
		}
	}

	// Folders
	rows, err := h.db.QueryContext(ctx, `
		SELECT id, parent_id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.connection_folders
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull connection folders: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var parentID sql.NullString
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &parentID, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan connection folder: %v", err)
		}
		resp.ConnectionFolders = append(resp.ConnectionFolders, &kodadbv1.SyncConnectionFolder{
			Id:               id,
			ParentId:         parentID.String,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.ConnectionFolders), func(i int) int64 { return resp.ConnectionFolders[i].GetRevision() })

	// Connections
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, folder_id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.connections
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull connections: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var folderID sql.NullString
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &folderID, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan connection: %v", err)
		}
		resp.Connections = append(resp.Connections, &kodadbv1.SyncConnection{
			Id:               id,
			FolderId:         folderID.String,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.Connections), func(i int) int64 { return resp.Connections[i].GetRevision() })

	// Worksheets
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, connection_id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.worksheets
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull worksheets: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var connID sql.NullString
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &connID, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan worksheet: %v", err)
		}
		resp.Worksheets = append(resp.Worksheets, &kodadbv1.SyncWorksheet{
			Id:               id,
			ConnectionId:     connID.String,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.Worksheets), func(i int) int64 { return resp.Worksheets[i].GetRevision() })

	// Workspaces
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.workspaces
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull workspaces: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan workspace: %v", err)
		}
		resp.Workspaces = append(resp.Workspaces, &kodadbv1.SyncWorkspace{
			Id:               id,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.Workspaces), func(i int) int64 { return resp.Workspaces[i].GetRevision() })

	// Query snippets
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.query_snippets
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull query snippets: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan query snippet: %v", err)
		}
		resp.QuerySnippets = append(resp.QuerySnippets, &kodadbv1.SyncQuerySnippet{
			Id:               id,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.QuerySnippets), func(i int) int64 { return resp.QuerySnippets[i].GetRevision() })

	// Settings
	rows, err = h.db.QueryContext(ctx, `
		SELECT key, encrypted_payload, revision, updated_at, deleted_at
		FROM db.settings
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, key ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull settings: %v", err)
	}
	for rows.Next() {
		var key, enc string
		var rev int64
		var rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&key, &enc, &rev, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan setting: %v", err)
		}
		resp.Settings = append(resp.Settings, &kodadbv1.SyncSetting{
			Key:              key,
			EncryptedPayload: enc,
			Revision:         rev,
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.Settings), func(i int) int64 { return resp.Settings[i].GetRevision() })

	// Vault tables
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, connection_id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.vault_tables
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull vault tables: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var connID sql.NullString
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &connID, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan vault table: %v", err)
		}
		resp.VaultTables = append(resp.VaultTables, &kodadbv1.SyncVaultTable{
			Id:               id,
			ConnectionId:     connID.String,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.VaultTables), func(i int) int64 { return resp.VaultTables[i].GetRevision() })

	// Vault entries
	rows, err = h.db.QueryContext(ctx, `
		SELECT id, connection_id, table_id, encrypted_payload, revision, created_at, updated_at, deleted_at
		FROM db.vault_entries
		WHERE user_id = $1 AND revision > $2
		ORDER BY revision ASC, created_at ASC
		LIMIT $3
	`, userID, sinceRev, fetchLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to pull vault entries: %v", err)
	}
	for rows.Next() {
		var id, enc string
		var connID, tableID sql.NullString
		var rev int64
		var createdAt, rowUpdatedAt time.Time
		var deletedAt sql.NullTime
		if err := rows.Scan(&id, &connID, &tableID, &enc, &rev, &createdAt, &rowUpdatedAt, &deletedAt); err != nil {
			_ = rows.Close()
			return nil, status.Errorf(codes.Internal, "failed to scan vault entry: %v", err)
		}
		resp.VaultEntries = append(resp.VaultEntries, &kodadbv1.SyncVaultEntry{
			Id:               id,
			ConnectionId:     connID.String,
			TableId:          tableID.String,
			EncryptedPayload: enc,
			Revision:         rev,
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
			UpdatedAt:        rowUpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        formatNullTime(deletedAt),
		})
	}
	_ = rows.Close()
	trackOverflow(len(resp.VaultEntries), func(i int) int64 { return resp.VaultEntries[i].GetRevision() })

	if hasOverflow {
		// Trim all slices to safeCutoff so the next pull from resp.Revision resumes cleanly without skipping rows.
		trim := func(n int, revAt func(int) int64) int {
			cut := n
			for cut > 0 && revAt(cut-1) > safeCutoff {
				cut--
			}
			return cut
		}
		resp.ConnectionFolders = resp.ConnectionFolders[:trim(len(resp.ConnectionFolders), func(i int) int64 { return resp.ConnectionFolders[i].GetRevision() })]
		resp.Connections = resp.Connections[:trim(len(resp.Connections), func(i int) int64 { return resp.Connections[i].GetRevision() })]
		resp.Worksheets = resp.Worksheets[:trim(len(resp.Worksheets), func(i int) int64 { return resp.Worksheets[i].GetRevision() })]
		resp.Workspaces = resp.Workspaces[:trim(len(resp.Workspaces), func(i int) int64 { return resp.Workspaces[i].GetRevision() })]
		resp.QuerySnippets = resp.QuerySnippets[:trim(len(resp.QuerySnippets), func(i int) int64 { return resp.QuerySnippets[i].GetRevision() })]
		resp.Settings = resp.Settings[:trim(len(resp.Settings), func(i int) int64 { return resp.Settings[i].GetRevision() })]
		resp.VaultTables = resp.VaultTables[:trim(len(resp.VaultTables), func(i int) int64 { return resp.VaultTables[i].GetRevision() })]
		resp.VaultEntries = resp.VaultEntries[:trim(len(resp.VaultEntries), func(i int) int64 { return resp.VaultEntries[i].GetRevision() })]
		resp.Revision = safeCutoff
	}

	return resp, nil
}
