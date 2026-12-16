package dto_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

func TestToUserResponse_CardOmitEmptyAndDefaultVisibility(t *testing.T) {
	u := &entity.User{
		BaseEntity: entity.BaseEntity{ID: 1, CreatedAt: time.Now().UTC()},
		Name:       "Ali Rezaei",
		FriendCode: "DR-7K9M2",
		SystemRole: enum.UserRoleUser,
		Status:     enum.UserStatusActive,
	}

	res := dto.ToUserResponse(u)
	if res.CardVisibility != enum.CardVisibilityPrivate {
		t.Fatalf("expected fallback CardVisibility PRIVATE, got %q", res.CardVisibility)
	}
	if res.CardNumber != nil {
		t.Fatalf("expected nil CardNumber, got %v", *res.CardNumber)
	}

	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal UserResponse failed: %v", err)
	}
	if strings.Contains(string(raw), `"card_number"`) {
		t.Fatalf("expected card_number to be omitted when nil, got %s", string(raw))
	}
	if !strings.Contains(string(raw), `"card_visibility":"PRIVATE"`) {
		t.Fatalf("expected card_visibility PRIVATE in JSON, got %s", string(raw))
	}

	card := "6037997512345670"
	u.CardNumber = &card
	u.CardVisibility = enum.CardVisibilityPublic
	resWithCard := dto.ToUserResponse(u)
	rawWithCard, err := json.Marshal(resWithCard)
	if err != nil {
		t.Fatalf("marshal UserResponse with card failed: %v", err)
	}
	if !strings.Contains(string(rawWithCard), `"card_number":"6037997512345670"`) {
		t.Fatalf("expected card_number in JSON when set, got %s", string(rawWithCard))
	}
}

func TestUserPreviewAndCounterpartyDTOs_CardOmitEmpty(t *testing.T) {
	preview := dto.UserPreviewResponse{ID: 5, Name: "Sara"}
	rawPreview, _ := json.Marshal(preview)
	if strings.Contains(string(rawPreview), `"card_number"`) {
		t.Fatalf("expected UserPreviewResponse card_number omitted when nil, got %s", string(rawPreview))
	}

	member := dto.FinancialReportMember{MemberID: 10, UserID: 5, Name: "Sara"}
	rawMember, _ := json.Marshal(member)
	if strings.Contains(string(rawMember), `"card_number"`) {
		t.Fatalf("expected FinancialReportMember card_number omitted when nil, got %s", string(rawMember))
	}

	settlementMember := dto.SettlementMemberResponse{MemberID: 10, UserID: 5, Name: "Sara"}
	rawSettle, _ := json.Marshal(settlementMember)
	if strings.Contains(string(rawSettle), `"card_number"`) {
		t.Fatalf("expected SettlementMemberResponse card_number omitted when nil, got %s", string(rawSettle))
	}
}
