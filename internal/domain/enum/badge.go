package enum

// BadgeTier represents the progression level of a permanent user badge.
// Declaration order mirrors progression ranking from NONE to DIAMOND.
type BadgeTier string

const (
	BadgeTierNone    BadgeTier = "NONE"
	BadgeTierBronze  BadgeTier = "BRONZE"
	BadgeTierSilver  BadgeTier = "SILVER"
	BadgeTierGold    BadgeTier = "GOLD"
	BadgeTierDiamond BadgeTier = "DIAMOND"
)

func (b BadgeTier) IsValid() bool {
	switch b {
	case BadgeTierNone, BadgeTierBronze, BadgeTierSilver, BadgeTierGold, BadgeTierDiamond:
		return true
	default:
		return false
	}
}

// Rank returns the numeric progression order of the tier (0 for NONE through 4 for DIAMOND).
func (t BadgeTier) Rank() int {
	switch t {
	case BadgeTierBronze:
		return 1
	case BadgeTierSilver:
		return 2
	case BadgeTierGold:
		return 3
	case BadgeTierDiamond:
		return 4
	default:
		return 0
	}
}

// BadgeKey identifies each permanent profile badge category.
type BadgeKey string

const (
	BadgeKeyGroupRegular        BadgeKey = "GROUP_REGULAR"
	BadgeKeyGroupManager        BadgeKey = "GROUP_MANAGER"
	BadgeKeyFastSettler         BadgeKey = "FAST_SETTLER"
	BadgeKeyExpenseLogger       BadgeKey = "EXPENSE_LOGGER"
	BadgeKeyChecklistHelper     BadgeKey = "CHECKLIST_HELPER"
	BadgeKeyGalleryPhotographer BadgeKey = "GALLERY_PHOTOGRAPHER"
	BadgeKeyPollParticipant     BadgeKey = "POLL_PARTICIPANT"
	BadgeKeySocialConnector     BadgeKey = "SOCIAL_CONNECTOR"
	BadgeKeyLuckyWinner         BadgeKey = "LUCKY_WINNER"
)

func (b BadgeKey) IsValid() bool {
	switch b {
	case BadgeKeyGroupRegular, BadgeKeyGroupManager, BadgeKeyFastSettler, BadgeKeyExpenseLogger, BadgeKeyChecklistHelper, BadgeKeyGalleryPhotographer, BadgeKeyPollParticipant, BadgeKeySocialConnector, BadgeKeyLuckyWinner:
		return true
	default:
		return false
	}
}

// BadgeSourceType identifies the domain source entity type recorded for progress idempotency.
type BadgeSourceType string

const (
	BadgeSourceTypeGroup         BadgeSourceType = "GROUP"
	BadgeSourceTypeExpense       BadgeSourceType = "EXPENSE"
	BadgeSourceTypeSettlement    BadgeSourceType = "SETTLEMENT"
	BadgeSourceTypeChecklistItem BadgeSourceType = "CHECKLIST_ITEM"
	BadgeSourceTypeGalleryMedia  BadgeSourceType = "GALLERY_MEDIA"
	BadgeSourceTypePollVote      BadgeSourceType = "POLL_VOTE"
	BadgeSourceTypeFriendship    BadgeSourceType = "FRIENDSHIP"
	BadgeSourceTypeLuckyDraw     BadgeSourceType = "LUCKY_DRAW"
)

func (b BadgeSourceType) IsValid() bool {
	switch b {
	case BadgeSourceTypeGroup, BadgeSourceTypeExpense, BadgeSourceTypeSettlement, BadgeSourceTypeChecklistItem, BadgeSourceTypeGalleryMedia, BadgeSourceTypePollVote, BadgeSourceTypeFriendship, BadgeSourceTypeLuckyDraw:
		return true
	default:
		return false
	}
}

// GroupAwardKey identifies each per-group closing award category.
type GroupAwardKey string

const (
	GroupAwardKeySponsor      GroupAwardKey = "GROUP_SPONSOR"
	GroupAwardKeyFastSettler  GroupAwardKey = "GROUP_FAST_SETTLER"
	GroupAwardKeyAccountant   GroupAwardKey = "GROUP_ACCOUNTANT"
	GroupAwardKeyAllRounder   GroupAwardKey = "GROUP_ALL_ROUNDER"
	GroupAwardKeyPhotographer GroupAwardKey = "GROUP_PHOTOGRAPHER"
	GroupAwardKeyDemocrat     GroupAwardKey = "GROUP_DEMOCRAT"
	GroupAwardKeyLuckyOne     GroupAwardKey = "GROUP_LUCKY_ONE"
	GroupAwardKeySpecialGuest GroupAwardKey = "GROUP_SPECIAL_GUEST"
)

func (g GroupAwardKey) IsValid() bool {
	switch g {
	case GroupAwardKeySponsor, GroupAwardKeyFastSettler, GroupAwardKeyAccountant, GroupAwardKeyAllRounder, GroupAwardKeyPhotographer, GroupAwardKeyDemocrat, GroupAwardKeyLuckyOne, GroupAwardKeySpecialGuest:
		return true
	default:
		return false
	}
}
