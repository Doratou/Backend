package decorator

import (
	"reflect"

	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

// Only allow-listed accounting values and identifiers are recorded; DTOs are never serialized.
func operationFields(input any) []domainlogger.Field {
	value := reflect.ValueOf(input)
	for value.IsValid() && value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if !value.IsValid() || value.Kind() != reflect.Struct {
		return nil
	}
	var fields []domainlogger.Field
	for _, item := range []struct{ name, key string }{
		{"ID", "id"}, {"UserID", "user_id"}, {"GroupID", "group_id"},
		{"CreatedByMemberID", "created_by_member_id"}, {"PaidByMemberID", "paid_by_member_id"},
		{"FromMemberID", "from_member_id"}, {"ToMemberID", "to_member_id"},
		{"AmountToman", "amount_toman"}, {"TotalAmountToman", "total_amount_toman"},
		{"TokenAmount", "token_amount"}, {"TokenCount", "token_count"}, {"PriceTokens", "price_tokens"},
		{"MemberLimit", "member_limit"}, {"ExtraDays", "extra_days"},
		{"AddedStorageMB", "added_storage_mb"}, {"AddedHamyarUses", "added_hamyar_uses"},
		{"SplitType", "split_type"}, {"Type", "type"}, {"Status", "status"}, {"Visibility", "visibility"},
	} {
		field := value.FieldByName(item.name)
		if !field.IsValid() || !field.CanInterface() {
			continue
		}
		for field.Kind() == reflect.Pointer {
			if field.IsNil() {
				field = reflect.Value{}
				break
			}
			field = field.Elem()
		}
		if !field.IsValid() {
			continue
		}
		switch field.Kind() {
		case reflect.String:
			fields = append(fields, domainlogger.String(item.key, field.String()))
		case reflect.Int, reflect.Int64, reflect.Int32:
			fields = append(fields, domainlogger.Int64(item.key, field.Int()))
		}
	}
	if user := value.FieldByName("User"); user.IsValid() && user.CanInterface() {
		fields = append(fields, operationFields(user.Interface())...)
	}
	return fields
}
