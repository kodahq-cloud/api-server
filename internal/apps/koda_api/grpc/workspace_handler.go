package grpc

import (
	"context"
	"encoding/json"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/rs/zerolog/log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

type WorkspaceHandler struct {
	pb.UnimplementedWorkspaceServiceServer
	workspaceService ports.WorkspaceService
	userService      platformports.UserService
	eventBus         ports.EventBus
	activityService  ports.ActivityService
}

func NewWorkspaceHandler(workspaceService ports.WorkspaceService, userService platformports.UserService, eventBus ports.EventBus, activityService ports.ActivityService) *WorkspaceHandler {
	return &WorkspaceHandler{
		workspaceService: workspaceService,
		userService:      userService,
		eventBus:         eventBus,
		activityService:  activityService,
	}
}

func (h *WorkspaceHandler) CreateWorkspace(ctx context.Context, req *pb.CreateWorkspaceRequest) (*pb.CreateWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	ws, err := h.workspaceService.CreateWorkspaceWithDEK(ctx, payload.UserID, req.GetName(), req.GetDekEncrypted(), int(req.GetSeats()))
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(ws)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:      ws.ID,
			Type:         pb.EventType_EVENT_TYPE_WORKSPACE_CREATED,
			WorkspaceId:  ws.ID,
			UserId:       payload.UserID,
			PayloadJson:  string(wsJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.CreateWorkspaceResponse{
		Workspace: domainWorkspaceToPB(ws),
	}, nil
}

func (h *WorkspaceHandler) UpdateWorkspace(ctx context.Context, req *pb.UpdateWorkspaceRequest) (*pb.UpdateWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	ws, err := h.workspaceService.UpdateWorkspace(ctx, req.GetWorkspaceId(), payload.UserID, req.GetName())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(ws)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:      ws.ID,
			Type:         pb.EventType_EVENT_TYPE_WORKSPACE_UPDATED,
			WorkspaceId:  ws.ID,
			UserId:       payload.UserID,
			PayloadJson:  string(wsJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.UpdateWorkspaceResponse{
		Workspace: domainWorkspaceToPB(ws),
	}, nil
}

func (h *WorkspaceHandler) DeleteWorkspace(ctx context.Context, req *pb.DeleteWorkspaceRequest) (*pb.DeleteWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.workspaceService.DeleteWorkspace(ctx, req.GetWorkspaceId(), payload.UserID, req.GetPassword())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:      req.GetWorkspaceId(),
			Type:         pb.EventType_EVENT_TYPE_WORKSPACE_DELETED,
			WorkspaceId:  req.GetWorkspaceId(),
			UserId:       payload.UserID,
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.DeleteWorkspaceResponse{
		Message: "Workspace deleted successfully",
	}, nil
}

func (h *WorkspaceHandler) ListTrashedWorkspaces(ctx context.Context, _ *pb.ListTrashedWorkspacesRequest) (*pb.ListTrashedWorkspacesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	list, err := h.workspaceService.ListTrashedWorkspaces(ctx, payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	pbList := make([]*pb.Workspace, 0, len(list))
	for _, ws := range list {
		pbList = append(pbList, domainWorkspaceWithUserToPB(ws))
	}
	return &pb.ListTrashedWorkspacesResponse{Workspaces: pbList}, nil
}

func (h *WorkspaceHandler) RestoreWorkspace(ctx context.Context, req *pb.RestoreWorkspaceRequest) (*pb.RestoreWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	restored, err := h.workspaceService.RestoreWorkspace(ctx, req.GetWorkspaceId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(restored)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, restored.ID, &pb.WorkspaceEvent{
			EventId:     restored.ID,
			Type:        pb.EventType_EVENT_TYPE_WORKSPACE_UPDATED,
			WorkspaceId: restored.ID,
			UserId:      payload.UserID,
			PayloadJson: string(wsJSON),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.RestoreWorkspaceResponse{
		Workspace: domainWorkspaceWithUserToPB(restored),
	}, nil
}

func (h *WorkspaceHandler) LeaveWorkspace(ctx context.Context, req *pb.LeaveWorkspaceRequest) (*pb.LeaveWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.workspaceService.LeaveWorkspace(ctx, req.GetWorkspaceId(), payload.UserID, req.GetPassword())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:      req.GetWorkspaceId(),
			Type:         pb.EventType_EVENT_TYPE_MEMBER_LEFT,
			WorkspaceId:  req.GetWorkspaceId(),
			UserId:       payload.UserID,
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.LeaveWorkspaceResponse{
		Message: "Left workspace successfully",
	}, nil
}

func (h *WorkspaceHandler) DowngradeWorkspace(ctx context.Context, req *pb.DowngradeWorkspaceRequest) (*pb.DowngradeWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	ws, err := h.workspaceService.DowngradeWorkspace(ctx, req.GetWorkspaceId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}
	// Free workspaces keep a shorter activity history: drop everything beyond the new retention window right away.
	if h.activityService != nil {
		if purged, err := h.activityService.PurgeWorkspaceActivities(ctx, ws.ID); err != nil {
			log.Warn().Err(err).Str("workspace_id", ws.ID).Msg("Failed to purge activity history after downgrade")
		} else if purged > 0 {
			log.Info().Int64("count", purged).Str("workspace_id", ws.ID).Msg("Purged activity history beyond Free retention after downgrade")
		}
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(ws)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:      ws.ID,
			Type:         pb.EventType_EVENT_TYPE_WORKSPACE_UPDATED,
			WorkspaceId:  ws.ID,
			UserId:       payload.UserID,
			PayloadJson:  string(wsJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.DowngradeWorkspaceResponse{
		Workspace: domainWorkspaceToPB(ws),
	}, nil
}

func (h *WorkspaceHandler) UpgradeWorkspace(ctx context.Context, req *pb.UpgradeWorkspaceRequest) (*pb.UpgradeWorkspaceResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	ws, err := h.workspaceService.UpgradeWorkspace(ctx, req.GetWorkspaceId(), payload.UserID, int(req.GetSeats()))
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(ws)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:      ws.ID,
			Type:         pb.EventType_EVENT_TYPE_WORKSPACE_UPDATED,
			WorkspaceId:  ws.ID,
			UserId:       payload.UserID,
			PayloadJson:  string(wsJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.UpgradeWorkspaceResponse{
		Workspace: domainWorkspaceToPB(ws),
	}, nil
}

func (h *WorkspaceHandler) RemoveWorkspaceUser(ctx context.Context, req *pb.RemoveWorkspaceUserRequest) (*pb.RemoveWorkspaceUserResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.workspaceService.RemoveWorkspaceUser(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:      req.GetWorkspaceId(),
			Type:         pb.EventType_EVENT_TYPE_MEMBER_LEFT,
			WorkspaceId:  req.GetWorkspaceId(),
			UserId:       req.GetTargetUserId(),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.RemoveWorkspaceUserResponse{
		Message: "Member removed successfully",
	}, nil
}

func (h *WorkspaceHandler) PullWorkspaces(ctx context.Context, req *pb.PullWorkspacesRequest) (*pb.PullWorkspacesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var lastSync *time.Time
	if req.GetLastSync() != "" {
		if t, err := time.Parse(time.RFC3339, req.GetLastSync()); err == nil {
			utc := t.UTC()
			lastSync = &utc
		} else if t, err := time.Parse(time.RFC3339Nano, req.GetLastSync()); err == nil {
			utc := t.UTC()
			lastSync = &utc
		}
	}

	workspaces, err := h.workspaceService.ListUserWorkspaces(ctx, payload.UserID, lastSync)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbWorkspaces []*pb.Workspace
	for _, ws := range workspaces {
		pbWorkspaces = append(pbWorkspaces, domainWorkspaceWithUserToPB(ws))
	}

	return &pb.PullWorkspacesResponse{
		Workspaces: pbWorkspaces,
	}, nil
}

func (h *WorkspaceHandler) GetTeams(ctx context.Context, req *pb.GetTeamsRequest) (*pb.WorkspaceTeamsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	teams, err := h.workspaceService.GetTeams(ctx, req.GetWorkspaceId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var members []*pb.TeamMember
	for _, m := range teams.Members {
		var role pb.WorkspaceRole
		switch m.Role {
		case domain.WorkspaceRoleOwner:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_OWNER
		case domain.WorkspaceRoleAdmin:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_ADMIN
		case domain.WorkspaceRoleMember:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER
		default:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER
		}

		members = append(members, &pb.TeamMember{
			Id:            m.ID,
			UserId:        m.UserID,
			Name:          m.Name,
			Email:         m.Email,
			Role:          role,
			Status:        string(m.Status),
			Projects:      m.Projects,
			ExpiresAtUnix: m.ExpiresAtUnix,
			IsExpired:     m.IsExpired,
		})
	}

	var wsType pb.WorkspaceType
	if teams.Type == domain.WorkspaceTypePro {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_PRO
	} else {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_FREE
	}

	var curStart, subEnd string
	if teams.CurrentPeriodStart != nil {
		curStart = teams.CurrentPeriodStart.Format("2006-01-02T15:04:05Z07:00")
	}
	if teams.SubscriptionEndAt != nil {
		subEnd = teams.SubscriptionEndAt.Format("2006-01-02T15:04:05Z07:00")
	}

	return &pb.WorkspaceTeamsResponse{
		WorkspaceId:        teams.WorkspaceID,
		WorkspaceName:      teams.WorkspaceName,
		Type:               wsType,
		SeatsLimit:         int32(teams.SeatsLimit),
		SeatsUsed:          int32(teams.SeatsUsed),
		CurrentPeriodStart: curStart,
		SubscriptionEndAt:  subEnd,
		IsExpired:          teams.IsExpired,
		Members:            members,
	}, nil
}

func (h *WorkspaceHandler) AddWorkspaceUser(ctx context.Context, req *pb.AddWorkspaceUserRequest) (*pb.AddWorkspaceUserResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var role domain.WorkspaceRole
	switch req.GetRole() {
	case pb.WorkspaceRole_WORKSPACE_ROLE_OWNER:
		role = domain.WorkspaceRoleOwner
	case pb.WorkspaceRole_WORKSPACE_ROLE_ADMIN:
		role = domain.WorkspaceRoleAdmin
	case pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER:
		role = domain.WorkspaceRoleMember
	default:
		role = domain.WorkspaceRoleMember
	}

	wu, err := h.workspaceService.AddWorkspaceUser(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId(), role, req.GetDekEncrypted())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wuJSON, _ := json.Marshal(wu)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:      wu.ID,
			Type:         pb.EventType_EVENT_TYPE_MEMBER_JOINED,
			WorkspaceId:  req.GetWorkspaceId(),
			UserId:       req.GetTargetUserId(),
			PayloadJson:  string(wuJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.AddWorkspaceUserResponse{
		Id:          wu.ID,
		WorkspaceId: wu.WorkspaceID,
		UserId:      wu.UserID,
		Role:        req.GetRole(),
		Status:      string(wu.Status),
	}, nil
}

func (h *WorkspaceHandler) LookupUserByEmail(ctx context.Context, req *pb.LookupUserByEmailRequest) (*pb.LookupUserByEmailResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	user, err := h.userService.LookupByEmail(ctx, req.GetEmail())
	if err != nil {
		return &pb.LookupUserByEmailResponse{
			Email:        req.GetEmail(),
			IsRegistered: false,
		}, nil
	}

	return &pb.LookupUserByEmailResponse{
		UserId:       user.ID,
		Name:         user.Name,
		Email:        user.Email,
		PublicKey:    user.PublicKey,
		Status:       user.Status,
		IsRegistered: user.Status == platformdomain.UserStatusActive && user.PublicKey != "",
	}, nil
}

func (h *WorkspaceHandler) InviteMember(ctx context.Context, req *pb.InviteMemberRequest) (*pb.InviteMemberResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var role domain.WorkspaceRole
	switch req.GetRole() {
	case pb.WorkspaceRole_WORKSPACE_ROLE_OWNER:
		role = domain.WorkspaceRoleOwner
	case pb.WorkspaceRole_WORKSPACE_ROLE_ADMIN:
		role = domain.WorkspaceRoleAdmin
	case pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER:
		role = domain.WorkspaceRoleMember
	default:
		role = domain.WorkspaceRoleMember
	}

	member, err := h.workspaceService.InviteMemberByEmail(
		ctx,
		req.GetWorkspaceId(),
		payload.UserID,
		req.GetName(),
		req.GetEmail(),
		role,
		req.GetProjects(),
		req.GetDekEncrypted(),
		req.GetInviteKey(),
	)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		memberJSON, _ := json.Marshal(member)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:     member.ID,
			Type:        pb.EventType_EVENT_TYPE_MEMBER_JOINED,
			WorkspaceId: req.GetWorkspaceId(),
			UserId:      member.UserID,
			PayloadJson: string(memberJSON),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.InviteMemberResponse{
		Member: &pb.TeamMember{
			Id:            member.ID,
			UserId:        member.UserID,
			Name:          member.Name,
			Email:         member.Email,
			Role:          req.GetRole(),
			Status:        string(member.Status),
			Projects:      member.Projects,
			ExpiresAtUnix: member.ExpiresAtUnix,
			IsExpired:     member.IsExpired,
		},
	}, nil
}

func (h *WorkspaceHandler) ResendInvitation(ctx context.Context, req *pb.ResendInvitationRequest) (*pb.ResendInvitationResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	expiresAtUnix, err := h.workspaceService.ResendInvitation(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.ResendInvitationResponse{
		Message:       "Invitation resent successfully",
		ExpiresAtUnix: expiresAtUnix,
	}, nil
}

func (h *WorkspaceHandler) RevokeInvitation(ctx context.Context, req *pb.RevokeInvitationRequest) (*pb.RevokeInvitationResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.workspaceService.RevokeInvitation(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.RevokeInvitationResponse{
		Message: "Invitation revoked successfully",
	}, nil
}

func (h *WorkspaceHandler) ListInvitations(ctx context.Context, req *pb.ListInvitationsRequest) (*pb.ListInvitationsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	invitations, err := h.workspaceService.ListUserInvitations(ctx, payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbInvs []*pb.WorkspaceInvitation
	for _, inv := range invitations {
		var role pb.WorkspaceRole
		switch inv.Role {
		case domain.WorkspaceRoleOwner:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_OWNER
		case domain.WorkspaceRoleAdmin:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_ADMIN
		case domain.WorkspaceRoleMember:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER
		default:
			role = pb.WorkspaceRole_WORKSPACE_ROLE_MEMBER
		}

		pbInvs = append(pbInvs, &pb.WorkspaceInvitation{
			Id:            inv.ID,
			WorkspaceId:   inv.WorkspaceID,
			WorkspaceName: inv.WorkspaceName,
			InviterName:   inv.InviterName,
			Role:          role,
			DekEncrypted:  inv.DEKEncrypted,
			InviteKey:     inv.InviteKey,
			CreatedAt:     inv.CreatedAt.UTC().Format(time.RFC3339),
			ExpiresAtUnix: inv.ExpiresAtUnix,
			IsExpired:     inv.IsExpired,
		})
	}

	return &pb.ListInvitationsResponse{
		Invitations: pbInvs,
	}, nil
}

func (h *WorkspaceHandler) AcceptInvitation(ctx context.Context, req *pb.AcceptInvitationRequest) (*pb.AcceptInvitationResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	ws, err := h.workspaceService.AcceptInvitation(ctx, req.GetInvitationId(), payload.UserID, req.GetDekEncrypted())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsJSON, _ := json.Marshal(ws)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:     ws.ID,
			Type:        pb.EventType_EVENT_TYPE_MEMBER_JOINED,
			WorkspaceId: ws.ID,
			UserId:      payload.UserID,
			PayloadJson: string(wsJSON),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.AcceptInvitationResponse{
		Workspace: domainWorkspaceToPB(ws),
	}, nil
}

func (h *WorkspaceHandler) RejectInvitation(ctx context.Context, req *pb.RejectInvitationRequest) (*pb.RejectInvitationResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.workspaceService.RejectInvitation(ctx, req.GetInvitationId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.RejectInvitationResponse{
		Message: "Invitation rejected successfully",
	}, nil
}

func domainWorkspaceToPB(ws *domain.Workspace) *pb.Workspace {
	if ws == nil {
		return nil
	}

	var wsType pb.WorkspaceType
	if ws.Type == domain.WorkspaceTypePro {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_PRO
	} else {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_FREE
	}

	var curStart, subEnd, deletedAt string
	if ws.CurrentPeriodStart != nil {
		curStart = ws.CurrentPeriodStart.UTC().Format(time.RFC3339)
	}
	if ws.SubscriptionEndAt != nil {
		subEnd = ws.SubscriptionEndAt.UTC().Format(time.RFC3339)
	}
	if ws.DeletedAt != nil {
		deletedAt = ws.DeletedAt.UTC().Format(time.RFC3339)
	}

	return &pb.Workspace{
		Id:                 ws.ID,
		Name:               ws.Name,
		Type:               wsType,
		Seats:              int32(ws.Seats),
		CurrentPeriodStart: curStart,
		SubscriptionEndAt:  subEnd,
		Status:             string(ws.Status),
		DeletedAt:          deletedAt,
		CreatedAt:          ws.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:          ws.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func domainWorkspaceWithUserToPB(ws *domain.WorkspaceWithUser) *pb.Workspace {
	if ws == nil {
		return nil
	}

	var wsType pb.WorkspaceType
	if ws.Type == domain.WorkspaceTypePro {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_PRO
	} else {
		wsType = pb.WorkspaceType_WORKSPACE_TYPE_FREE
	}

	var curStart, subEnd, deletedAt string
	if ws.CurrentPeriodStart != nil {
		curStart = ws.CurrentPeriodStart.UTC().Format(time.RFC3339)
	}
	if ws.SubscriptionEndAt != nil {
		subEnd = ws.SubscriptionEndAt.UTC().Format(time.RFC3339)
	}
	if ws.DeletedAt != nil {
		deletedAt = ws.DeletedAt.UTC().Format(time.RFC3339)
	}

	return &pb.Workspace{
		Id:                 ws.ID,
		Name:               ws.Name,
		Type:               wsType,
		Seats:              int32(ws.Seats),
		CurrentPeriodStart: curStart,
		SubscriptionEndAt:  subEnd,
		Status:             string(ws.Status),
		Role:               string(ws.Role),
		DekEncrypted:       ws.DEKEncrypted,
		DeletedAt:          deletedAt,
		CreatedAt:          ws.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:          ws.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (h *WorkspaceHandler) GetUserResourceAccess(ctx context.Context, req *pb.GetUserResourceAccessRequest) (*pb.GetUserResourceAccessResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	res, err := h.workspaceService.GetUserResourceAccess(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId(), req.GetResourceType())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	pbItems := make([]*pb.ResourceAccessItem, 0, len(res.Items))
	for _, it := range res.Items {
		pbItems = append(pbItems, &pb.ResourceAccessItem{
			ResourceType: it.ResourceType,
			ResourceId:   it.ResourceID,
			HasAccess:    it.HasAccess,
			Role:         it.Role,
		})
	}
	return &pb.GetUserResourceAccessResponse{
		WorkspaceId:  res.WorkspaceID,
		TargetUserId: res.TargetUserID,
		Items:        pbItems,
		CanManage:    res.CanManage,
	}, nil
}

func (h *WorkspaceHandler) SetUserResourceAccess(ctx context.Context, req *pb.SetUserResourceAccessRequest) (*pb.SetUserResourceAccessResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	assignments := make([]*domain.ResourceAccessItem, 0, len(req.GetAssignments()))
	for _, a := range req.GetAssignments() {
		assignments = append(assignments, &domain.ResourceAccessItem{
			ResourceType: a.GetResourceType(),
			ResourceID:   a.GetResourceId(),
			HasAccess:    a.GetHasAccess(),
			Role:         a.GetRole(),
		})
	}

	updated, err := h.workspaceService.SetUserResourceAccess(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId(), assignments)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	pbItems := make([]*pb.ResourceAccessItem, 0, len(updated))
	for _, it := range updated {
		pbItems = append(pbItems, &pb.ResourceAccessItem{
			ResourceType: it.ResourceType,
			ResourceId:   it.ResourceID,
			HasAccess:    it.HasAccess,
			Role:         it.Role,
		})
	}
	return &pb.SetUserResourceAccessResponse{
		Message: "Resource access updated",
		Items:   pbItems,
	}, nil
}
