package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
)

type luckyDrawService struct {
	drawRepo domain_db.LuckyDrawRepository
	userRepo domain_db.UserRepository
	dbTrx    database.TrxManager
	random   adapter.RandomGenerator
	eventPub event.Publisher
}

func NewLuckyDrawService(drawRepo domain_db.LuckyDrawRepository, userRepo domain_db.UserRepository, dbTrx database.TrxManager, random adapter.RandomGenerator, eventPub event.Publisher) adapter.LuckyDrawService {
	event.Register(eventPub, event.LuckyDrawCreated{}, event.LuckyDrawCompleted{})
	return &luckyDrawService{drawRepo: drawRepo, userRepo: userRepo, dbTrx: dbTrx, random: random, eventPub: eventPub}
}

func (s *luckyDrawService) Create(ctx context.Context, userID, groupID int64, req dto.CreateLuckyDrawRequest) (*dto.LuckyDrawResponse, error) {
	title := strings.TrimSpace(req.Title)
	if !validLuckyDrawText(title, 200) {
		return nil, exception.ErrBadRequest
	}
	candidates, err := luckyDrawCandidates(req.DrawType, req.Candidates)
	if err != nil {
		return nil, err
	}
	draw := &entity.LuckyDraw{Title: title, DrawType: req.DrawType, Candidates: candidates, Status: enum.LuckyDrawStatusDraft}
	var groupTitle, creatorName string
	err = s.withGroupAccess(ctx, userID, groupID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		draw.GroupID = group.ID
		draw.CreatedByMemberID = member.ID
		if err := s.validateCandidateUsers(trxCtx, group.ID, candidates); err != nil {
			return err
		}
		if err := s.drawRepo.Create(trxCtx, draw); err != nil {
			return err
		}
		groupTitle = group.Title
		if member.User != nil {
			creatorName = member.User.Name
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	response := dto.ToLuckyDrawResponse(draw, false, draw.CreatedByMemberID)
	snapshots := make([]event.LuckyDrawCandidateSnapshot, len(response.Candidates))
	for i, c := range response.Candidates {
		snapshots[i] = event.LuckyDrawCandidateSnapshot{Type: c.Type, Value: c.Value}
	}
	if err := event.Publish(ctx, s.eventPub, event.LuckyDrawCreated{
		BaseEvent:     event.BaseEvent{At: response.CreatedAt},
		DrawID:        response.ID,
		GroupID:       groupID,
		GroupTitle:    groupTitle,
		CreatorUserID: userID,
		CreatorName:   creatorName,
		Title:         response.Title,
		Candidates:    snapshots,
	}); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish LuckyDrawCreated for draw %d: %v", response.ID, err)
	}
	return &response, nil
}

func (s *luckyDrawService) List(ctx context.Context, userID, groupID int64, req dto.ListLuckyDrawsRequest) (*dto.PaginatedResponse[dto.LuckyDrawListItem], error) {
	page, limit, offset, err := luckyDrawPagination(req.Page, req.Limit)
	if err != nil {
		return nil, err
	}
	var status *enum.LuckyDrawStatus
	if req.Status != "" {
		if req.Status != enum.LuckyDrawStatusDraft && req.Status != enum.LuckyDrawStatusCompleted {
			return nil, exception.ErrBadRequest
		}
		status = &req.Status
	}
	var response dto.PaginatedResponse[dto.LuckyDrawListItem]
	err = s.withGroupAccess(ctx, userID, groupID, false, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		draws, total, err := s.drawRepo.FindByGroupID(trxCtx, group.ID, status, limit, offset)
		if err != nil {
			return err
		}
		items := make([]dto.LuckyDrawListItem, 0, len(draws))
		for _, draw := range draws {
			item := dto.ToLuckyDrawListItem(draw, group.Status != enum.GroupStatusActive, member.ID)
			if member.ID == 0 {
				item.CanRun = false
				canDelete := group.IsActiveAt(time.Now()) && draw.Status == enum.LuckyDrawStatusDraft
				item.CanDelete = &canDelete
			}
			items = append(items, item)
		}
		response = dto.PaginatedResponse[dto.LuckyDrawListItem]{Items: items, Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: total}}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &response, nil
}

func (s *luckyDrawService) Get(ctx context.Context, userID, groupID, drawID int64) (*dto.LuckyDrawResponse, error) {
	var response dto.LuckyDrawResponse
	err := s.withDrawAccess(ctx, userID, groupID, drawID, false, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, draw *entity.LuckyDraw) error {
		response = dto.ToLuckyDrawResponse(draw, group.Status != enum.GroupStatusActive, member.ID)
		if member.ID == 0 {
			response.CanRun = false
			canDelete := group.IsActiveAt(time.Now()) && draw.Status == enum.LuckyDrawStatusDraft
			response.CanDelete = &canDelete
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &response, nil
}

func (s *luckyDrawService) Update(ctx context.Context, userID, groupID, drawID int64, req dto.UpdateLuckyDrawRequest) (*dto.LuckyDrawResponse, error) {
	if req.Title == nil && req.Candidates == nil && req.DrawType == nil {
		return nil, exception.ErrBadRequest
	}
	var title *string
	if req.Title != nil {
		value := strings.TrimSpace(*req.Title)
		if !validLuckyDrawText(value, 200) {
			return nil, exception.ErrBadRequest
		}
		title = &value
	}
	var response dto.LuckyDrawResponse
	err := s.withDrawAccess(ctx, userID, groupID, drawID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, draw *entity.LuckyDraw) error {
		if draw.CreatedByMemberID != member.ID {
			return exception.ErrLuckyDrawCreatorRequired
		}
		if draw.Status != enum.LuckyDrawStatusDraft {
			return exception.ErrLuckyDrawCompleted
		}
		drawType := draw.DrawType
		if req.DrawType != nil {
			drawType = *req.DrawType
		}
		input := make([]dto.LuckyDrawCandidateInput, 0, len(draw.Candidates))
		for _, candidate := range draw.Candidates {
			weight := candidate.Weight
			entry := dto.LuckyDrawCandidateInput{Type: candidate.Type, Value: candidate.Value}
			if drawType == enum.LuckyDrawTypeWeighted {
				entry.Weight = &weight
			}
			input = append(input, entry)
		}
		if req.Candidates != nil {
			input = *req.Candidates
		}
		candidates, err := luckyDrawCandidates(drawType, input)
		if err != nil {
			return err
		}
		if err := s.validateCandidateUsers(trxCtx, group.ID, candidates); err != nil {
			return err
		}
		draw.DrawType = drawType
		draw.Candidates = candidates
		if title != nil {
			draw.Title = *title
		}
		if err := s.drawRepo.UpdateDraft(trxCtx, draw); err != nil {
			return err
		}
		response = dto.ToLuckyDrawResponse(draw, false, member.ID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &response, nil
}

func (s *luckyDrawService) Delete(ctx context.Context, userID, groupID, drawID int64) error {
	return s.withDrawAccess(ctx, userID, groupID, drawID, true, true, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, draw *entity.LuckyDraw) error {
		if draw.CreatedByMemberID != member.ID && group.CreatedByUserID != userID && !groupadmin.Allows(trxCtx, userID, groupID, groupadmin.DeleteDraw) {
			return exception.ErrLuckyDrawDeleteForbidden
		}
		if draw.Status != enum.LuckyDrawStatusDraft {
			return exception.ErrLuckyDrawDeleteCompleted
		}
		return s.drawRepo.DeleteDraft(trxCtx, groupID, drawID)
	})
}

func (s *luckyDrawService) Run(ctx context.Context, userID, groupID, drawID int64) (*dto.LuckyDrawResponse, error) {
	var response dto.LuckyDrawResponse
	var groupTitle string
	var completedNow bool
	err := s.withDrawAccess(ctx, userID, groupID, drawID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, draw *entity.LuckyDraw) error {
		if draw.Status == enum.LuckyDrawStatusCompleted {
			response = dto.ToLuckyDrawResponse(draw, false, member.ID)
			return nil
		}
		if draw.Status != enum.LuckyDrawStatusDraft {
			return exception.Wrap(exception.ErrInternal, fmt.Errorf("unexpected lucky draw status"))
		}
		index, err := s.pickCandidate(draw.DrawType, draw.Candidates)
		if err != nil {
			return exception.Wrap(exception.ErrInternal, err)
		}
		draw.ResultIndex = &index
		if err := s.drawRepo.Complete(trxCtx, draw); err != nil {
			return err
		}
		response = dto.ToLuckyDrawResponse(draw, false, member.ID)
		groupTitle = group.Title
		completedNow = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if completedNow && response.Result != nil {
		drawnAt := time.Now().UTC()
		if response.CompletedAt != nil {
			drawnAt = *response.CompletedAt
		}
		if err := event.Publish(ctx, s.eventPub, event.LuckyDrawCompleted{
			BaseEvent:   event.BaseEvent{At: drawnAt},
			DrawID:      response.ID,
			GroupID:     groupID,
			GroupTitle:  groupTitle,
			ActorUserID: userID,
			Title:       response.Title,
			Winner: event.LuckyDrawCandidateSnapshot{
				Type:  response.Result.Type,
				Value: response.Result.Value,
			},
		}); err != nil {
			log.Printf("[EVENTBUS WARNING] failed to publish LuckyDrawCompleted for draw %d: %v", response.ID, err)
		}
	}
	return &response, nil
}

func (s *luckyDrawService) withGroupAccess(ctx context.Context, userID, groupID int64, write, moderate bool, fn func(context.Context, *entity.Group, *entity.GroupMember) error) error {
	if userID <= 0 || groupID <= 0 {
		return exception.ErrBadRequest
	}
	return s.dbTrx.WithTransaction(ctx, func(trxCtx context.Context) error {
		user, err := s.userRepo.FindByID(trxCtx, userID)
		if err != nil {
			return err
		}
		if user.Status != enum.UserStatusActive {
			return exception.ErrUserInactive
		}
		group, err := s.drawRepo.FindGroupByID(trxCtx, groupID)
		if err != nil {
			return err
		}
		if (!write && groupadmin.Allows(trxCtx, userID, groupID, groupadmin.Read)) || (write && moderate && groupadmin.Allows(trxCtx, userID, groupID, groupadmin.DeleteDraw)) {
			if user.SystemRole != enum.UserRoleAdmin {
				return exception.ErrForbiddenRole
			}
			if write && !group.IsActiveAt(time.Now()) {
				return exception.ErrLuckyDrawGroupInactive
			}
			return fn(trxCtx, group, &entity.GroupMember{})
		}
		if groupadmin.IsScoped(trxCtx) {
			return exception.ErrForbiddenRole
		}
		member, err := s.drawRepo.FindActiveMemberByUserID(trxCtx, groupID, userID)
		if err != nil {
			return err
		}
		if member.Status != enum.GroupMemberStatusActive || member.LeftAt != nil {
			return exception.ErrLuckyDrawForbidden
		}
		if write && !group.IsActiveAt(time.Now()) {
			return exception.ErrLuckyDrawGroupInactive
		}
		return fn(trxCtx, group, member)
	})
}

func (s *luckyDrawService) withDrawAccess(ctx context.Context, userID, groupID, drawID int64, write, moderate bool, fn func(context.Context, *entity.Group, *entity.GroupMember, *entity.LuckyDraw) error) error {
	if drawID <= 0 {
		return exception.ErrBadRequest
	}
	return s.withGroupAccess(ctx, userID, groupID, write, moderate, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		var draw *entity.LuckyDraw
		var err error
		if write {
			draw, err = s.drawRepo.FindByIDForUpdate(trxCtx, groupID, drawID)
		} else {
			draw, err = s.drawRepo.FindByID(trxCtx, groupID, drawID)
		}
		if err != nil {
			return err
		}
		return fn(trxCtx, group, member, draw)
	})
}

func (s *luckyDrawService) pickCandidate(drawType enum.LuckyDrawType, candidates []entity.LuckyDrawCandidate) (int, error) {
	if s.random == nil {
		return 0, fmt.Errorf("random generator is not configured")
	}
	if len(candidates) < 2 || len(candidates) > 100 {
		return 0, fmt.Errorf("invalid stored candidate count")
	}
	if drawType == enum.LuckyDrawTypeEqual {
		value, err := s.random.Int64n(int64(len(candidates)))
		if err != nil {
			return 0, err
		}
		if value < 0 || value >= int64(len(candidates)) {
			return 0, fmt.Errorf("random generator returned an out-of-range value")
		}
		return int(value), nil
	}
	if drawType != enum.LuckyDrawTypeWeighted {
		return 0, fmt.Errorf("invalid stored draw type")
	}
	var total int64
	for _, candidate := range candidates {
		if candidate.Weight <= 0 || candidate.Weight > 10000 {
			return 0, fmt.Errorf("invalid stored percentage")
		}
		total += int64(candidate.Weight)
	}
	if total != 10000 {
		return 0, fmt.Errorf("stored percentages must total 100")
	}
	value, err := s.random.Int64n(total)
	if err != nil {
		return 0, err
	}
	if value < 0 || value >= total {
		return 0, fmt.Errorf("random generator returned an out-of-range value")
	}
	for i, candidate := range candidates {
		if value < int64(candidate.Weight) {
			return i, nil
		}
		value -= int64(candidate.Weight)
	}
	return 0, fmt.Errorf("could not select a lucky draw candidate")
}

func luckyDrawCandidates(drawType enum.LuckyDrawType, input []dto.LuckyDrawCandidateInput) ([]entity.LuckyDrawCandidate, error) {
	if drawType != enum.LuckyDrawTypeEqual && drawType != enum.LuckyDrawTypeWeighted {
		return nil, exception.ErrLuckyDrawInvalidType
	}
	if len(input) < 2 || len(input) > 100 {
		return nil, exception.ErrLuckyDrawInvalidCandidates
	}
	candidates := make([]entity.LuckyDrawCandidate, 0, len(input))
	seen := make(map[string]struct{}, len(input))
	var total entity.LuckyDrawPercentage
	for i, candidate := range input {
		var value json.RawMessage
		var key string
		switch candidate.Type {
		case enum.LuckyDrawCandidateTypeText:
			var title string
			if err := json.Unmarshal(candidate.Value, &title); err != nil {
				return nil, exception.ErrLuckyDrawInvalidCandidates
			}
			title = strings.TrimSpace(title)
			if !validLuckyDrawText(title, 255) {
				return nil, exception.ErrLuckyDrawInvalidCandidates
			}
			value, _ = json.Marshal(title)
			key = "TEXT:" + strings.ToLower(title)
		case enum.LuckyDrawCandidateTypeUser:
			var id int64
			if err := json.Unmarshal(candidate.Value, &id); err != nil || id <= 0 {
				return nil, exception.ErrLuckyDrawInvalidCandidates
			}
			value = json.RawMessage(strconv.FormatInt(id, 10))
			key = "USER:" + strconv.FormatInt(id, 10)
		default:
			return nil, exception.ErrLuckyDrawInvalidCandidates
		}
		if _, exists := seen[key]; exists {
			return nil, exception.ErrLuckyDrawDuplicateCandidates
		}
		seen[key] = struct{}{}
		weight := entity.LuckyDrawPercentage(10000 / len(input))
		if i < 10000%len(input) {
			weight++
		}
		if drawType == enum.LuckyDrawTypeWeighted {
			if candidate.Weight == nil || *candidate.Weight <= 0 || *candidate.Weight > 10000 {
				return nil, exception.ErrLuckyDrawInvalidPercentages
			}
			weight = *candidate.Weight
		} else if candidate.Weight != nil && *candidate.Weight != weight {
			return nil, exception.ErrLuckyDrawInvalidPercentages
		}
		total += weight
		candidates = append(candidates, entity.LuckyDrawCandidate{Type: candidate.Type, Value: value, Weight: weight})
	}
	if total != 10000 {
		return nil, exception.ErrLuckyDrawInvalidPercentages
	}
	return candidates, nil
}

func (s *luckyDrawService) validateCandidateUsers(ctx context.Context, groupID int64, candidates []entity.LuckyDrawCandidate) error {
	ids := make([]int64, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Type == enum.LuckyDrawCandidateTypeUser {
			var id int64
			if err := json.Unmarshal(candidate.Value, &id); err != nil {
				return exception.ErrLuckyDrawInvalidCandidates
			}
			ids = append(ids, id)
		}
	}
	active, err := s.drawRepo.FindActiveCandidateUserIDs(ctx, groupID, ids)
	if err != nil {
		return err
	}
	if len(active) != len(ids) {
		return exception.ErrLuckyDrawCandidateNotMember
	}
	return nil
}

func validLuckyDrawText(value string, maxLength int) bool {
	return value != "" && utf8.ValidString(value) && !strings.ContainsRune(value, '\x00') && utf8.RuneCountInString(value) <= maxLength
}

func luckyDrawPagination(page, limit int) (int, int, int, error) {
	if page < 0 || limit < 0 || limit > 100 {
		return 0, 0, 0, exception.ErrBadRequest
	}
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = 20
	}
	if page-1 > int(^uint(0)>>1)/limit {
		return 0, 0, 0, exception.ErrBadRequest
	}
	return page, limit, (page - 1) * limit, nil
}
