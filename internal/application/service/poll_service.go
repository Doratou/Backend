package service

import (
	"context"
	"errors"
	"log"
	"math"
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
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
)

type pollService struct {
	pollRepo domain_db.PollRepository
	userRepo domain_db.UserRepository
	dbTrx    database.TrxManager
	eventPub event.Publisher
	log      domainlogger.Logger
}

func NewPollService(pollRepo domain_db.PollRepository, userRepo domain_db.UserRepository, dbTrx database.TrxManager, eventPub event.Publisher, logs ...domainlogger.Logger) adapter.PollService {
	var log domainlogger.Logger
	if len(logs) > 0 {
		log = logs[0]
	}
	log = domainlogger.OrNop(log).With(domainlogger.String("component", "poll.service"))
	event.Register(eventPub, event.PollCreated{}, event.PollClosed{}, event.PollVoted{})
	return &pollService{pollRepo: pollRepo, userRepo: userRepo, dbTrx: dbTrx, eventPub: eventPub, log: log}
}

func (s *pollService) Create(ctx context.Context, userID, groupID int64, req dto.CreatePollRequest) (*dto.PollResponse, error) {
	poll, err := newPoll(req)
	if err != nil {
		return nil, err
	}
	var response dto.PollResponse
	var createdEv event.PollCreated
	err = s.withGroupAccess(ctx, userID, groupID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		poll.GroupID = group.ID
		poll.CreatedByMemberID = member.ID
		if err := s.pollRepo.CreateWithOptions(trxCtx, poll); err != nil {
			return err
		}
		response = dto.ToPollResponse(poll, domain_db.PollVoteSummary{}, false)
		var creatorName string
		if member.User != nil {
			creatorName = member.User.Name
		}
		options := make([]string, len(response.Options))
		for i, opt := range response.Options {
			options[i] = opt.Title
		}
		createdEv = event.PollCreated{
			BaseEvent:     event.BaseEvent{At: poll.CreatedAt},
			PollID:        response.ID,
			GroupID:       groupID,
			GroupTitle:    group.Title,
			CreatorUserID: userID,
			CreatorName:   creatorName,
			Question:      response.Question,
			Options:       options,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := event.Publish(ctx, s.eventPub, createdEv); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish PollCreated for poll %d: %v", response.ID, err)
	}
	s.log.Info(ctx, "poll created", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", response.ID), domainlogger.String("visibility", string(response.Visibility)))
	return &response, nil
}

func (s *pollService) List(ctx context.Context, userID, groupID int64, req dto.ListPollsRequest) (*dto.PollListResponse, error) {
	page, limit, offset, err := pollPagination(req.Page, req.Limit)
	if err != nil {
		return nil, err
	}
	var status *enum.PollStatus
	if req.Status != "" {
		parsed := enum.PollStatus(req.Status)
		if parsed != enum.PollStatusActive && parsed != enum.PollStatusInactive {
			return nil, exception.ErrBadRequest
		}
		status = &parsed
	}
	var response dto.PollListResponse
	err = s.withGroupAccess(ctx, userID, groupID, false, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		polls, total, err := s.pollRepo.FindByGroupID(trxCtx, group.ID, status, limit, offset)
		if err != nil {
			return err
		}
		var summaries map[int64]domain_db.PollVoteSummary
		if len(polls) > 0 {
			pollIDs := make([]int64, 0, len(polls))
			for _, poll := range polls {
				pollIDs = append(pollIDs, poll.ID)
			}
			summaries, err = s.pollRepo.FindVoteSummaries(trxCtx, group.ID, member.ID, pollIDs)
			if err != nil {
				return err
			}
		}
		items := make([]dto.PollListItem, 0, len(polls))
		for _, poll := range polls {
			summary := summaries[poll.ID]
			items = append(items, dto.ToPollListItem(poll, summary, group.Status != enum.GroupStatusActive))
		}
		response = dto.PollListResponse{
			Items: items, Pagination: dto.PollPaginationResponse{Page: page, Limit: limit, Total: total},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Debug(ctx, "polls listed", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID))
	return &response, nil
}

func (s *pollService) Get(ctx context.Context, userID, groupID, pollID int64) (*dto.PollResponse, error) {
	var response *dto.PollResponse
	err := s.withPollAccess(ctx, userID, groupID, pollID, false, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		var err error
		response, err = s.pollResponse(trxCtx, group, member, poll)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Debug(ctx, "poll viewed", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	return response, nil
}

func (s *pollService) Vote(ctx context.Context, userID, groupID, pollID int64, req dto.VotePollRequest) (*dto.PollVoteResponse, error) {
	if len(req.OptionIDs) == 0 {
		return nil, exception.ErrBadRequest
	}
	seen := make(map[int64]struct{}, len(req.OptionIDs))
	for _, optionID := range req.OptionIDs {
		if optionID <= 0 {
			return nil, exception.ErrBadRequest
		}
		if _, exists := seen[optionID]; exists {
			return nil, exception.ErrPollDuplicateVoteOptions
		}
		seen[optionID] = struct{}{}
	}
	var response dto.PollVoteResponse
	err := s.withPollAccess(ctx, userID, groupID, pollID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		if poll.Status != enum.PollStatusActive {
			return exception.ErrPollClosed
		}
		if !poll.AllowMultipleChoices && len(req.OptionIDs) != 1 {
			return exception.ErrPollSingleChoiceRequired
		}
		votes, err := s.pollRepo.ReplaceVotes(trxCtx, poll.ID, member.ID, req.OptionIDs)
		if err != nil {
			return err
		}
		response = dto.ToPollVoteResponse(poll.ID, votes)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := event.Publish(ctx, s.eventPub, event.PollVoted{
		BaseEvent:   event.BaseEvent{At: time.Now().UTC()},
		PollID:      pollID,
		GroupID:     groupID,
		VoterUserID: userID,
		OptionIDs:   append([]int64(nil), req.OptionIDs...),
	}); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish PollVoted for poll %d: %v", pollID, err)
	}
	s.log.Info(ctx, "poll vote saved", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	return &response, nil
}

func (s *pollService) WithdrawVote(ctx context.Context, userID, groupID, pollID int64) error {
	err := s.withPollAccess(ctx, userID, groupID, pollID, true, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		if poll.Status != enum.PollStatusActive {
			return exception.ErrPollClosed
		}
		return s.pollRepo.DeleteVote(trxCtx, poll.ID, member.ID)
	})
	if err == nil {
		s.log.Info(ctx, "poll vote withdrawn", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	}
	return err
}

func (s *pollService) ListVoters(ctx context.Context, userID, groupID, pollID int64, req dto.ListPollVotersRequest) (*dto.PollVoterListResponse, error) {
	page, limit, offset, err := pollPagination(req.Page, req.Limit)
	if err != nil {
		return nil, err
	}
	var response dto.PollVoterListResponse
	err = s.withPollAccess(ctx, userID, groupID, pollID, false, false, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		if poll.Visibility != enum.PollVisibilityPublic {
			return exception.ErrPollPrivate
		}
		votes, total, err := s.pollRepo.FindVotesByPollID(trxCtx, poll.ID, limit, offset)
		if err != nil {
			return err
		}
		items := make([]dto.PollVoterResponse, 0, len(votes))
		for _, vote := range votes {
			items = append(items, dto.ToPollVoterResponse(vote))
		}
		response = dto.PollVoterListResponse{
			Items: items, Pagination: dto.PollPaginationResponse{Page: page, Limit: limit, Total: total},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Debug(ctx, "poll voters listed", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	return &response, nil
}

func (s *pollService) Close(ctx context.Context, userID, groupID, pollID int64) (*dto.PollStatusResponse, error) {
	var response dto.PollStatusResponse
	var closedEv event.PollClosed
	err := s.withPollAccess(ctx, userID, groupID, pollID, true, true, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		if poll.CreatedByMemberID != member.ID && !groupadmin.Allows(trxCtx, userID, groupID, groupadmin.ModeratePoll) {
			return exception.ErrPollCreatorRequired
		}
		if poll.Status != enum.PollStatusActive {
			return exception.ErrPollClosed
		}
		if err := s.pollRepo.Close(trxCtx, poll, enum.PollStatusActive); err != nil {
			return err
		}
		summaries, err := s.pollRepo.FindVoteSummaries(trxCtx, group.ID, member.ID, []int64{poll.ID})
		if err != nil {
			return err
		}
		detail := dto.ToPollResponse(poll, summaries[poll.ID], false)
		response = dto.ToPollStatusResponse(poll)

		totalVotes := int(detail.TotalVotes)
		results := make([]event.PollOptionTally, 0, len(detail.Options))
		var maxVotes int64
		for _, opt := range detail.Options {
			var pct float64
			if detail.TotalVotes > 0 {
				pct = math.Round(float64(opt.VoteCount)*10000/float64(detail.TotalVotes)) / 100
			}
			if opt.VoteCount > maxVotes {
				maxVotes = opt.VoteCount
			}
			results = append(results, event.PollOptionTally{
				OptionID:   opt.ID,
				Text:       opt.Title,
				VoteCount:  int(opt.VoteCount),
				Percentage: pct,
			})
		}
		winners := make([]event.PollOptionTally, 0)
		if maxVotes > 0 {
			for _, r := range results {
				if int64(r.VoteCount) == maxVotes {
					winners = append(winners, r)
				}
			}
		}
		closedAt := time.Now().UTC()
		if response.ClosedAt != nil {
			closedAt = *response.ClosedAt
		}
		closedEv = event.PollClosed{
			BaseEvent:      event.BaseEvent{At: closedAt},
			PollID:         poll.ID,
			GroupID:        groupID,
			GroupTitle:     group.Title,
			ClosedByUserID: userID,
			Question:       detail.Question,
			TotalVotes:     totalVotes,
			Results:        results,
			WinningOptions: winners,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := event.Publish(ctx, s.eventPub, closedEv); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish PollClosed for poll %d: %v", pollID, err)
	}
	s.log.Info(ctx, "poll closed", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	return &response, nil
}

func (s *pollService) Delete(ctx context.Context, userID, groupID, pollID int64) error {
	err := s.withPollAccess(ctx, userID, groupID, pollID, true, true, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) error {
		if poll.CreatedByMemberID != member.ID && !groupadmin.Allows(trxCtx, userID, groupID, groupadmin.ModeratePoll) {
			return exception.ErrPollCreatorRequired
		}
		return s.pollRepo.DeleteByID(trxCtx, group.ID, poll.ID)
	})
	if err == nil {
		s.log.Info(ctx, "poll deleted", domainlogger.Int64("user_id", userID), domainlogger.Int64("group_id", groupID), domainlogger.Int64("poll_id", pollID))
	}
	return err
}

func (s *pollService) withGroupAccess(ctx context.Context, userID, groupID int64, write, moderate bool, fn func(context.Context, *entity.Group, *entity.GroupMember) error) error {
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
		group, err := s.pollRepo.FindGroupByID(trxCtx, groupID)
		if err != nil {
			return err
		}
		if (!write && groupadmin.Allows(trxCtx, userID, groupID, groupadmin.Read)) || (write && moderate && groupadmin.Allows(trxCtx, userID, groupID, groupadmin.ModeratePoll)) {
			if user.SystemRole != enum.UserRoleAdmin {
				return exception.ErrForbiddenRole
			}
			if write && !group.IsActiveAt(time.Now()) {
				return exception.ErrPollGroupInactive
			}
			return fn(trxCtx, group, &entity.GroupMember{})
		}
		if groupadmin.IsScoped(trxCtx) {
			return exception.ErrForbiddenRole
		}
		member, err := s.pollRepo.FindActiveMemberByUserID(trxCtx, groupID, userID)
		if errors.Is(err, exception.ErrGroupMemberNotFound) {
			return exception.ErrPollForbidden
		}
		if err != nil {
			return err
		}
		if member.Status != enum.GroupMemberStatusActive || member.LeftAt != nil {
			return exception.ErrPollForbidden
		}
		if write && !group.IsActiveAt(time.Now()) {
			return exception.ErrPollGroupInactive
		}
		return fn(trxCtx, group, member)
	})
}

func (s *pollService) withPollAccess(ctx context.Context, userID, groupID, pollID int64, write, moderate bool, fn func(context.Context, *entity.Group, *entity.GroupMember, *entity.Poll) error) error {
	if pollID <= 0 {
		return exception.ErrBadRequest
	}
	return s.withGroupAccess(ctx, userID, groupID, write, moderate, func(trxCtx context.Context, group *entity.Group, member *entity.GroupMember) error {
		poll, err := s.pollRepo.FindByID(trxCtx, group.ID, pollID)
		if err != nil {
			return err
		}
		return fn(trxCtx, group, member, poll)
	})
}

func (s *pollService) pollResponse(ctx context.Context, group *entity.Group, member *entity.GroupMember, poll *entity.Poll) (*dto.PollResponse, error) {
	summaries, err := s.pollRepo.FindVoteSummaries(ctx, group.ID, member.ID, []int64{poll.ID})
	if err != nil {
		return nil, err
	}
	response := dto.ToPollResponse(poll, summaries[poll.ID], group.Status != enum.GroupStatusActive)
	return &response, nil
}

func newPoll(req dto.CreatePollRequest) (*entity.Poll, error) {
	question := strings.TrimSpace(req.Question)
	if !validPollText(question, 500) {
		return nil, exception.ErrBadRequest
	}
	if req.Visibility != enum.PollVisibilityPublic && req.Visibility != enum.PollVisibilityPrivate {
		return nil, exception.ErrBadRequest
	}
	if len(req.Options) < 2 {
		return nil, exception.ErrPollInvalidOptions
	}
	options := make([]*entity.PollOption, 0, len(req.Options))
	seen := make(map[string]struct{}, len(req.Options))
	for _, value := range req.Options {
		title := strings.TrimSpace(value)
		if !validPollText(title, 255) {
			return nil, exception.ErrPollInvalidOptions
		}
		key := strings.ToLower(title)
		if _, exists := seen[key]; exists {
			return nil, exception.ErrPollDuplicateOptions
		}
		seen[key] = struct{}{}
		options = append(options, &entity.PollOption{Title: title})
	}
	return &entity.Poll{Question: question, Visibility: req.Visibility, AllowMultipleChoices: req.AllowMultipleChoices, Status: enum.PollStatusActive, Options: options}, nil
}

func validPollText(value string, maxLength int) bool {
	return value != "" && utf8.ValidString(value) && !strings.ContainsRune(value, '\x00') && utf8.RuneCountInString(value) <= maxLength
}

func pollPagination(page, limit int) (int, int, int, error) {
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
