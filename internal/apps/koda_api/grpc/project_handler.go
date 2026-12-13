package grpc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

type ProjectHandler struct {
	pb.UnimplementedProjectServiceServer
	projectService  ports.ProjectService
	activityService ports.ActivityService
	eventBus        ports.EventBus
}

func isWriteBehindActive(svc any) bool {
	if c, ok := svc.(interface{ IsWriteBehindEnabled() bool }); ok {
		return c.IsWriteBehindEnabled()
	}
	return false
}

func NewProjectHandler(projectService ports.ProjectService, activityService ports.ActivityService, eventBus ports.EventBus) *ProjectHandler {
	return &ProjectHandler{
		projectService:  projectService,
		activityService: activityService,
		eventBus:        eventBus,
	}
}

func (h *ProjectHandler) CreateProject(ctx context.Context, req *pb.CreateProjectRequest) (*pb.CreateProjectResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	project, err := h.projectService.CreateProject(ctx, req.GetWorkspaceId(), payload.UserID, req.GetName(), req.GetDescription())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		projJSON, _ := json.Marshal(project)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, req.GetWorkspaceId(), &pb.WorkspaceEvent{
			EventId:      project.ID,
			Type:         pb.EventType_EVENT_TYPE_PROJECT_CREATED,
			WorkspaceId:  req.GetWorkspaceId(),
			UserId:       payload.UserID,
			PayloadJson:  string(projJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.CreateProjectResponse{
		Project: domainProjectToPB(project),
	}, nil
}

func (h *ProjectHandler) UpdateProject(ctx context.Context, req *pb.UpdateProjectRequest) (*pb.UpdateProjectResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	project, err := h.projectService.UpdateProject(ctx, req.GetProjectId(), payload.UserID, req.GetName(), req.GetDescription())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		projJSON, _ := json.Marshal(project)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, project.WorkspaceID, &pb.WorkspaceEvent{
			EventId:      project.ID,
			Type:         pb.EventType_EVENT_TYPE_PROJECT_UPDATED,
			WorkspaceId:  project.WorkspaceID,
			UserId:       payload.UserID,
			PayloadJson:  string(projJSON),
			Timestamp:    time.Now().UTC().Unix(),
		})
	}

	return &pb.UpdateProjectResponse{
		Message: "Project updated successfully",
	}, nil
}

func (h *ProjectHandler) DeleteProject(ctx context.Context, req *pb.DeleteProjectRequest) (*pb.DeleteProjectResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if err := h.projectService.DeleteProject(ctx, req.GetProjectId(), payload.UserID); err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.DeleteProjectResponse{
		Message: "Project deleted successfully",
	}, nil
}

func (h *ProjectHandler) PullProjects(ctx context.Context, req *pb.PullProjectsRequest) (*pb.PullProjectsResponse, error) {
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

	projects, err := h.projectService.PullProjects(ctx, req.GetWorkspaceId(), payload.UserID, lastSync)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbProjects []*pb.Project
	for _, p := range projects {
		pbProjects = append(pbProjects, domainProjectWithRoleToPB(p))
	}

	return &pb.PullProjectsResponse{
		Projects: pbProjects,
	}, nil
}

func (h *ProjectHandler) GetUserProjectAccess(ctx context.Context, req *pb.GetUserProjectAccessRequest) (*pb.GetUserProjectAccessResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	result, err := h.projectService.GetUserProjectAccess(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId())
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbProjects []*pb.MemberProjectAccess
	for _, p := range result.Projects {
		pbProjects = append(pbProjects, &pb.MemberProjectAccess{
			ProjectId:          p.ProjectID,
			ProjectName:        p.ProjectName,
			ProjectDescription: p.ProjectDescription,
			HasAccess:          p.HasAccess,
			Role:               string(p.Role),
			CanManage:          p.CanManage,
		})
	}

	return &pb.GetUserProjectAccessResponse{
		TargetUserId:   result.TargetUserID,
		TargetUserName: result.TargetUserName,
		TargetUserRole: result.TargetUserRole,
		Projects:       pbProjects,
		CanManage:      result.CanManage,
	}, nil
}

func (h *ProjectHandler) SetUserProjectAccess(ctx context.Context, req *pb.SetUserProjectAccessRequest) (*pb.SetUserProjectAccessResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var assignments []domain.ProjectAccessAssignment
	for _, a := range req.GetAssignments() {
		assignments = append(assignments, domain.ProjectAccessAssignment{
			ProjectID: a.GetProjectId(),
			HasAccess: a.GetHasAccess(),
			Role:      domain.ProjectRole(a.GetRole()),
		})
	}

	updatedProjects, err := h.projectService.SetUserProjectAccess(ctx, req.GetWorkspaceId(), payload.UserID, req.GetTargetUserId(), assignments)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbProjects []*pb.MemberProjectAccess
	for _, p := range updatedProjects {
		pbProjects = append(pbProjects, &pb.MemberProjectAccess{
			ProjectId:          p.ProjectID,
			ProjectName:        p.ProjectName,
			ProjectDescription: p.ProjectDescription,
			HasAccess:          p.HasAccess,
			Role:               string(p.Role),
			CanManage:          p.CanManage,
		})
	}

	return &pb.SetUserProjectAccessResponse{
		Message:  "User project access updated successfully",
		Projects: pbProjects,
	}, nil
}

func (h *ProjectHandler) GetProjectMembers(ctx context.Context, req *pb.GetProjectMembersRequest) (*pb.GetProjectMembersResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	res, err := h.projectService.GetProjectMembers(ctx, req.GetWorkspaceId(), req.GetProjectId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbMembers []*pb.ProjectMemberDetail
	for _, m := range res.Members {
		pbMembers = append(pbMembers, &pb.ProjectMemberDetail{
			UserId:        m.UserID,
			Name:          m.Name,
			Email:         m.Email,
			WorkspaceRole: string(m.WorkspaceRole),
			HasAccess:     m.HasAccess,
			ProjectRole:   string(m.ProjectRole),
			CanManage:     m.CanManage,
		})
	}

	return &pb.GetProjectMembersResponse{
		ProjectId:   res.ProjectID,
		ProjectName: res.ProjectName,
		CanManage:   res.CanManage,
		Members:     pbMembers,
	}, nil
}

func (h *ProjectHandler) SetProjectMembers(ctx context.Context, req *pb.SetProjectMembersRequest) (*pb.SetProjectMembersResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var assignments []domain.ProjectMemberAssignment
	for _, a := range req.GetAssignments() {
		assignments = append(assignments, domain.ProjectMemberAssignment{
			UserID:    a.GetUserId(),
			HasAccess: a.GetHasAccess(),
			Role:      domain.ProjectRole(a.GetRole()),
		})
	}

	members, err := h.projectService.SetProjectMembers(ctx, req.GetWorkspaceId(), req.GetProjectId(), payload.UserID, assignments)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbMembers []*pb.ProjectMemberDetail
	for _, m := range members {
		pbMembers = append(pbMembers, &pb.ProjectMemberDetail{
			UserId:        m.UserID,
			Name:          m.Name,
			Email:         m.Email,
			WorkspaceRole: string(m.WorkspaceRole),
			HasAccess:     m.HasAccess,
			ProjectRole:   string(m.ProjectRole),
			CanManage:     m.CanManage,
		})
	}

	return &pb.SetProjectMembersResponse{
		Message: "Project members updated successfully",
		Members: pbMembers,
	}, nil
}

func parseLastSync(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func (h *ProjectHandler) PullEnvironments(ctx context.Context, req *pb.PullEnvironmentsRequest) (*pb.PullEnvironmentsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	envs, err := h.projectService.PullEnvironments(ctx, req.GetProjectId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	lastSync, hasLastSync := parseLastSync(req.GetLastSync())
	var pbEnvs []*pb.Environment
	for _, e := range envs {
		if hasLastSync && !e.UpdatedAt.IsZero() && !e.UpdatedAt.After(lastSync) {
			continue
		}
		pbEnvs = append(pbEnvs, domainEnvironmentToPB(e))
	}

	return &pb.PullEnvironmentsResponse{
		Environments: pbEnvs,
	}, nil
}

func (h *ProjectHandler) UpsertEnvironment(ctx context.Context, req *pb.UpsertEnvironmentRequest) (*pb.UpsertEnvironmentResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	domEnv := pbEnvironmentToDomain(req.GetEnvironment())
	if domEnv == nil {
		return nil, status.Errorf(codes.InvalidArgument, "environment data required")
	}

	saved, err := h.projectService.UpsertEnvironment(ctx, req.GetProjectId(), payload.UserID, domEnv)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil && !isWriteBehindActive(h.projectService) {
		wsID, _ := h.projectService.GetProjectWorkspaceID(ctx, req.GetProjectId(), payload.UserID)
		envJSON, _ := json.Marshal(saved)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, wsID, &pb.WorkspaceEvent{
			EventId:     saved.ID,
			Type:        pb.EventType_EVENT_TYPE_ENVIRONMENT_UPSERTED,
			WorkspaceId: wsID,
			UserId:      payload.UserID,
			PayloadJson: string(envJSON),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.UpsertEnvironmentResponse{
		Environment: domainEnvironmentToPB(saved),
	}, nil
}

func (h *ProjectHandler) DeleteEnvironment(ctx context.Context, req *pb.DeleteEnvironmentRequest) (*pb.DeleteEnvironmentResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.projectService.DeleteEnvironment(ctx, req.GetProjectId(), req.GetEnvironmentId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil {
		wsID, _ := h.projectService.GetProjectWorkspaceID(ctx, req.GetProjectId(), payload.UserID)
		delPayload, _ := json.Marshal(map[string]string{
			"project_id":     req.GetProjectId(),
			"environment_id": req.GetEnvironmentId(),
		})
		_ = h.eventBus.PublishWorkspaceEvent(ctx, wsID, &pb.WorkspaceEvent{
			EventId:     req.GetEnvironmentId(),
			Type:        pb.EventType_EVENT_TYPE_ENVIRONMENT_DELETED,
			WorkspaceId: wsID,
			UserId:      payload.UserID,
			PayloadJson: string(delPayload),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.DeleteEnvironmentResponse{
		Message: "Environment deleted successfully",
	}, nil
}

func (h *ProjectHandler) SyncEnvironments(ctx context.Context, req *pb.SyncEnvironmentsRequest) (*pb.SyncEnvironmentsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var domEnvs []*domain.Environment
	for _, pe := range req.GetEnvironments() {
		if e := pbEnvironmentToDomain(pe); e != nil {
			domEnvs = append(domEnvs, e)
		}
	}

	res, err := h.projectService.SyncEnvironments(ctx, req.GetProjectId(), payload.UserID, domEnvs)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	if h.eventBus != nil && !isWriteBehindActive(h.projectService) {
		wsID, _ := h.projectService.GetProjectWorkspaceID(ctx, req.GetProjectId(), payload.UserID)
		envJSON, _ := json.Marshal(res)
		_ = h.eventBus.PublishWorkspaceEvent(ctx, wsID, &pb.WorkspaceEvent{
			EventId:     req.GetProjectId(),
			Type:        pb.EventType_EVENT_TYPE_ENVIRONMENT_UPSERTED,
			WorkspaceId: wsID,
			UserId:      payload.UserID,
			PayloadJson: string(envJSON),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	var pbEnvs []*pb.Environment
	for _, e := range res {
		pbEnvs = append(pbEnvs, domainEnvironmentToPB(e))
	}

	return &pb.SyncEnvironmentsResponse{
		Environments: pbEnvs,
	}, nil
}

func (h *ProjectHandler) PullFolders(ctx context.Context, req *pb.PullFoldersRequest) (*pb.PullFoldersResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	folders, err := h.projectService.PullFolders(ctx, req.GetProjectId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	lastSync, hasLastSync := parseLastSync(req.GetLastSync())
	var pbFolders []*pb.Folder
	for _, f := range folders {
		if hasLastSync && !f.UpdatedAt.IsZero() && !f.UpdatedAt.After(lastSync) {
			continue
		}
		pbFolders = append(pbFolders, domainFolderToPB(f))
	}

	return &pb.PullFoldersResponse{
		Folders: pbFolders,
	}, nil
}

func (h *ProjectHandler) UpsertFolder(ctx context.Context, req *pb.UpsertFolderRequest) (*pb.UpsertFolderResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	domFolder := pbFolderToDomain(req.GetFolder())
	if domFolder == nil {
		return nil, status.Errorf(codes.InvalidArgument, "folder data required")
	}

	saved, err := h.projectService.UpsertFolder(ctx, req.GetProjectId(), payload.UserID, domFolder)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.UpsertFolderResponse{
		Folder: domainFolderToPB(saved),
	}, nil
}

func (h *ProjectHandler) DeleteFolder(ctx context.Context, req *pb.DeleteFolderRequest) (*pb.DeleteFolderResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.projectService.DeleteFolder(ctx, req.GetProjectId(), req.GetFolderId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.DeleteFolderResponse{
		Message: "Folder deleted successfully",
	}, nil
}

func (h *ProjectHandler) SyncFolders(ctx context.Context, req *pb.SyncFoldersRequest) (*pb.SyncFoldersResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var domFolders []*domain.Folder
	for _, pf := range req.GetFolders() {
		if f := pbFolderToDomain(pf); f != nil {
			domFolders = append(domFolders, f)
		}
	}

	res, err := h.projectService.SyncFolders(ctx, req.GetProjectId(), payload.UserID, domFolders)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbFolders []*pb.Folder
	for _, f := range res {
		pbFolders = append(pbFolders, domainFolderToPB(f))
	}

	return &pb.SyncFoldersResponse{
		Folders: pbFolders,
	}, nil
}

func (h *ProjectHandler) PullRequests(ctx context.Context, req *pb.PullRequestsRequest) (*pb.PullRequestsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	reqs, err := h.projectService.PullRequests(ctx, req.GetProjectId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	lastSync, hasLastSync := parseLastSync(req.GetLastSync())
	var pbReqs []*pb.Request
	for _, r := range reqs {
		if hasLastSync && !r.UpdatedAt.IsZero() && !r.UpdatedAt.After(lastSync) {
			continue
		}
		pbReqs = append(pbReqs, domainRequestToPB(r))
	}

	return &pb.PullRequestsResponse{
		Requests: pbReqs,
	}, nil
}

func (h *ProjectHandler) UpsertRequest(ctx context.Context, req *pb.UpsertRequestRequest) (*pb.UpsertRequestResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	domReq := pbRequestToDomain(req.GetRequest())
	if domReq == nil {
		return nil, status.Errorf(codes.InvalidArgument, "request data required")
	}

	saved, err := h.projectService.UpsertRequest(ctx, req.GetProjectId(), payload.UserID, domReq)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.UpsertRequestResponse{
		Request: domainRequestToPB(saved),
	}, nil
}

func (h *ProjectHandler) DeleteRequest(ctx context.Context, req *pb.DeleteRequestRequest) (*pb.DeleteRequestResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.projectService.DeleteRequest(ctx, req.GetProjectId(), req.GetRequestId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.DeleteRequestResponse{
		Message: "Request deleted successfully",
	}, nil
}

func (h *ProjectHandler) SyncRequests(ctx context.Context, req *pb.SyncRequestsRequest) (*pb.SyncRequestsResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var domReqs []*domain.Request
	for _, pr := range req.GetRequests() {
		if r := pbRequestToDomain(pr); r != nil {
			domReqs = append(domReqs, r)
		}
	}

	res, err := h.projectService.SyncRequests(ctx, req.GetProjectId(), payload.UserID, domReqs)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbReqs []*pb.Request
	for _, r := range res {
		pbReqs = append(pbReqs, domainRequestToPB(r))
	}

	return &pb.SyncRequestsResponse{
		Requests: pbReqs,
	}, nil
}

func (h *ProjectHandler) PullTestSuites(ctx context.Context, req *pb.PullTestSuitesRequest) (*pb.PullTestSuitesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	suites, err := h.projectService.PullTestSuites(ctx, req.GetProjectId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	lastSync, hasLastSync := parseLastSync(req.GetLastSync())
	var pbSuites []*pb.TestSuite
	for _, s := range suites {
		if hasLastSync && !s.UpdatedAt.IsZero() && !s.UpdatedAt.After(lastSync) {
			continue
		}
		pbSuites = append(pbSuites, domainTestSuiteToPB(s))
	}

	return &pb.PullTestSuitesResponse{
		TestSuites: pbSuites,
	}, nil
}

func (h *ProjectHandler) UpsertTestSuite(ctx context.Context, req *pb.UpsertTestSuiteRequest) (*pb.UpsertTestSuiteResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	domSuite := pbTestSuiteToDomain(req.GetTestSuite())
	if domSuite == nil {
		return nil, status.Errorf(codes.InvalidArgument, "test suite data required")
	}

	saved, err := h.projectService.UpsertTestSuite(ctx, req.GetProjectId(), payload.UserID, domSuite)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.UpsertTestSuiteResponse{
		TestSuite: domainTestSuiteToPB(saved),
	}, nil
}

func (h *ProjectHandler) DeleteTestSuite(ctx context.Context, req *pb.DeleteTestSuiteRequest) (*pb.DeleteTestSuiteResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	err := h.projectService.DeleteTestSuite(ctx, req.GetProjectId(), req.GetTestSuiteId(), payload.UserID)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.DeleteTestSuiteResponse{
		Message: "Test suite deleted successfully",
	}, nil
}

func (h *ProjectHandler) SyncTestSuites(ctx context.Context, req *pb.SyncTestSuitesRequest) (*pb.SyncTestSuitesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var domSuites []*domain.TestSuite
	for _, ps := range req.GetTestSuites() {
		if s := pbTestSuiteToDomain(ps); s != nil {
			domSuites = append(domSuites, s)
		}
	}

	res, err := h.projectService.SyncTestSuites(ctx, req.GetProjectId(), payload.UserID, domSuites)
	if err != nil {
		return nil, platformgrpc.ToStatusError(err)
	}

	var pbSuites []*pb.TestSuite
	for _, s := range res {
		pbSuites = append(pbSuites, domainTestSuiteToPB(s))
	}

	return &pb.SyncTestSuitesResponse{
		TestSuites: pbSuites,
	}, nil
}

func domainFolderToPB(f *domain.Folder) *pb.Folder {
	if f == nil {
		return nil
	}

	parentID := ""
	if f.ParentID != nil {
		parentID = *f.ParentID
	}

	return &pb.Folder{
		Id:        f.ID,
		ParentId:  parentID,
		ProjectId: f.ProjectID,
		Name:      f.Name,
		Sort:      int32(f.Sort),
		CreatedAt: f.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: f.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func pbFolderToDomain(pf *pb.Folder) *domain.Folder {
	if pf == nil {
		return nil
	}

	id := strings.TrimPrefix(pf.GetId(), "folder-")

	var parentID *string
	if pf.GetParentId() != "" {
		pID := strings.TrimPrefix(pf.GetParentId(), "folder-")
		if _, err := uuid.Parse(pID); err == nil {
			parentID = &pID
		}
	}

	return &domain.Folder{
		ID:        id,
		ParentID:  parentID,
		ProjectID: pf.GetProjectId(),
		Name:      pf.GetName(),
		Sort:      int(pf.GetSort()),
	}
}

func domainRequestToPB(r *domain.Request) *pb.Request {
	if r == nil {
		return nil
	}

	folderID := ""
	if r.FolderID != nil {
		folderID = *r.FolderID
	}

	config := ""
	if r.Config != nil {
		config = *r.Config
	}

	return &pb.Request{
		Id:        r.ID,
		FolderId:  folderID,
		ProjectId: r.ProjectID,
		Name:      r.Name,
		Type:      string(r.Type),
		Config:    config,
		Sort:      int32(r.Sort),
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func pbRequestToDomain(pr *pb.Request) *domain.Request {
	if pr == nil {
		return nil
	}

	id := strings.TrimPrefix(pr.GetId(), "req-")

	var folderID *string
	if pr.GetFolderId() != "" {
		fID := strings.TrimPrefix(pr.GetFolderId(), "folder-")
		if _, err := uuid.Parse(fID); err == nil {
			folderID = &fID
		}
	}

	var config *string
	if pr.GetConfig() != "" {
		cfg := pr.GetConfig()
		config = &cfg
	}

	reqType := strings.ToLower(strings.TrimSpace(pr.GetType()))
	if reqType != "rest" && reqType != "graphql" && reqType != "grpc" && reqType != "websocket" {
		reqType = "rest"
	}

	return &domain.Request{
		ID:        id,
		FolderID:  folderID,
		ProjectID: pr.GetProjectId(),
		Name:      pr.GetName(),
		Type:      domain.RequestType(reqType),
		Config:    config,
		Sort:      int(pr.GetSort()),
	}
}


func domainEnvironmentToPB(e *domain.Environment) *pb.Environment {

	if e == nil {
		return nil
	}

	var pbVals []*pb.EnvironmentValue
	for _, v := range e.Values {
		pbVals = append(pbVals, &pb.EnvironmentValue{
			Id:        v.ID,
			EnvId:     v.EnvID,
			Name:      v.Name,
			Value:     v.Value,
			CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: v.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}

	return &pb.Environment{
		Id:        e.ID,
		ProjectId: e.ProjectID,
		Name:      e.Name,
		Color:     e.Color,
		Values:    pbVals,
		CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: e.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func pbEnvironmentToDomain(pe *pb.Environment) *domain.Environment {
	if pe == nil {
		return nil
	}

	var vals []*domain.EnvironmentValue
	for _, pv := range pe.GetValues() {
		vals = append(vals, &domain.EnvironmentValue{
			ID:    pv.GetId(),
			EnvID: pv.GetEnvId(),
			Name:  pv.GetName(),
			Value: pv.GetValue(),
		})
	}

	return &domain.Environment{
		ID:        pe.GetId(),
		ProjectID: pe.GetProjectId(),
		Name:      pe.GetName(),
		Color:     pe.GetColor(),
		Values:    vals,
	}
}

func domainProjectToPB(p *domain.Project) *pb.Project {
	if p == nil {
		return nil
	}

	return &pb.Project{
		Id:          p.ID,
		WorkspaceId: p.WorkspaceID,
		Name:        p.Name,
		Description: p.Description,
		Status:      string(p.Status),
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func domainProjectWithRoleToPB(p *domain.ProjectWithRole) *pb.Project {
	if p == nil {
		return nil
	}

	return &pb.Project{
		Id:          p.ID,
		WorkspaceId: p.WorkspaceID,
		Name:        p.Name,
		Description: p.Description,
		Role:        string(p.Role),
		Status:      string(p.Status),
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func domainTestSuiteToPB(s *domain.TestSuite) *pb.TestSuite {
	if s == nil {
		return nil
	}

	config := ""
	if s.Config != nil {
		config = *s.Config
	}

	return &pb.TestSuite{
		Id:        s.ID,
		ProjectId: s.ProjectID,
		Name:      s.Name,
		Config:    config,
		Sort:      int32(s.Sort),
		CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: s.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func pbTestSuiteToDomain(ps *pb.TestSuite) *domain.TestSuite {
	if ps == nil {
		return nil
	}

	id := strings.TrimPrefix(ps.GetId(), "suite-")
	var config *string
	if ps.GetConfig() != "" {
		cfg := ps.GetConfig()
		config = &cfg
	}

	return &domain.TestSuite{
		ID:        id,
		ProjectID: ps.GetProjectId(),
		Name:      ps.GetName(),
		Config:    config,
		Sort:      int(ps.GetSort()),
	}
}

