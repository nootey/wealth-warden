package utils

import (
	"fmt"
	"regexp"
	"strings"
	"wealth-warden/internal/apperr"

	"gorm.io/gorm"
)

var ErrUnknownFilterField = apperr.New(apperr.Invalid, "unknown filter field")

type FieldMetadata struct {
	Column       string
	Join         string
	FilterColumn string
	OrEquals     bool
}

// FieldMap lists every field a client may filter on. Field names come from the URL, so
// ApplyFilters rejects any that is missing here.
var FieldMap = map[string]map[string]FieldMetadata{
	"transactions": {
		"category": {
			Column:       "categories.name",
			FilterColumn: "categories.id",
			Join:         "LEFT JOIN categories ON categories.id = transactions.category_id",
			OrEquals:     true,
		},
		"account": {
			Column:       "accounts.name",
			FilterColumn: "accounts.id",
			Join:         "LEFT JOIN accounts ON accounts.id = transactions.account_id",
			OrEquals:     true,
		},
		"direction": {
			Column:   "direction",
			OrEquals: true,
		},
		"amount":      {Column: "transactions.amount"},
		"txn_date":    {Column: "transactions.txn_date"},
		"description": {Column: "transactions.description"},
	},
	"transfers": {
		"from": {
			Column:       "from_accounts.name",
			FilterColumn: "from_accounts.id",
			Join:         "LEFT JOIN transactions AS from_txn ON from_txn.id = transfers.transaction_outflow_id LEFT JOIN accounts AS from_accounts ON from_accounts.id = from_txn.account_id",
			OrEquals:     true,
		},
		"to": {
			Column:       "to_accounts.name",
			FilterColumn: "to_accounts.id",
			Join:         "LEFT JOIN transactions AS to_txn ON to_txn.id = transfers.transaction_inflow_id LEFT JOIN accounts AS to_accounts ON to_accounts.id = to_txn.account_id",
			OrEquals:     true,
		},
		"txn_date": {
			Column:       "from_txn.txn_date",
			FilterColumn: "from_txn.txn_date",
			Join:         "LEFT JOIN transactions AS from_txn ON from_txn.id = transfers.transaction_outflow_id",
			OrEquals:     false,
		},
	},
	"users": {
		"role": {
			Column:       "roles.name",
			FilterColumn: "roles.id",
			Join:         "", // empty, so we don't add a 2nd join
			OrEquals:     true,
		},
		"id":              {Column: "users.id"},
		"email":           {Column: "users.email"},
		"display_name":    {Column: "users.display_name"},
		"email_confirmed": {Column: "users.email_confirmed"},
	},
	"investment_assets": {
		"account": {
			Column:       "accounts.name",
			FilterColumn: "accounts.id",
			Join:         "LEFT JOIN accounts ON accounts.id = investment_assets.account_id",
			OrEquals:     true,
		},
	},
	"transaction_templates": {
		"category": {
			Column:       "categories.name",
			FilterColumn: "categories.id",
			Join:         "LEFT JOIN categories ON categories.id = transaction_templates.category_id",
			OrEquals:     true,
		},
		"account": {
			Column:       "accounts.name",
			FilterColumn: "accounts.id",
			Join:         "LEFT JOIN accounts ON accounts.id = transaction_templates.account_id",
			OrEquals:     true,
		},
		"to_account": {
			Column: "to_accounts.name",
			Join:   "LEFT JOIN accounts AS to_accounts ON to_accounts.id = transaction_templates.to_account_id",
		},
	},
	"invitations": {
		"role": {
			Column: "roles.name",
			Join:   "LEFT JOIN roles ON roles.id = invitations.role_id",
		},
	},
	"investment_trades": {
		"asset.name": {
			Column:       "investment_assets.name",
			FilterColumn: "investment_assets.name",
			Join:         "LEFT JOIN investment_assets ON investment_assets.id = investment_trades.asset_id",
			OrEquals:     false,
		},
		"asset.ticker": {
			Column:       "investment_assets.ticker",
			FilterColumn: "investment_assets.ticker",
			Join:         "LEFT JOIN investment_assets ON investment_assets.id = investment_trades.asset_id",
			OrEquals:     false,
		},
		"trade_type":     {Column: "investment_trades.trade_type"},
		"quantity":       {Column: "investment_trades.quantity"},
		"price_per_unit": {Column: "investment_trades.price_per_unit"},
		"txn_date":       {Column: "investment_trades.txn_date"},
		"value_at_buy":   {Column: "investment_trades.value_at_buy"},
		"current_value":  {Column: "investment_trades.current_value"},
		"profit_loss":    {Column: "investment_trades.profit_loss"},
	},
	"logs": {
		"causer_id":  {Column: "causer_id", OrEquals: true},
		"event":      {Column: "event", OrEquals: true},
		"category":   {Column: "category", OrEquals: true},
		"created_at": {Column: "created_at"},
	},
	"jobs": {
		"queue": {Column: "queue", OrEquals: true},
		"kind":  {Column: "kind", OrEquals: true},
		"id":    {Column: "id"},
	},
}

var reDateOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func resolveMeta(source, field string) (FieldMetadata, bool) {
	m, ok := FieldMap[source]
	if !ok {
		return FieldMetadata{}, false
	}
	meta, ok2 := m[field]
	return meta, ok2
}

func isString(v any) bool { _, ok := v.(string); return ok }

func asText(col string) string { return col + "::text" }

func GetRequiredJoins(filters []Filter, extra ...string) []string {
	needed := make(map[string]struct{})

	for _, f := range filters {
		if meta, ok := resolveMeta(f.Source, f.Field); ok && meta.Join != "" { // <— NEW
			needed[meta.Join] = struct{}{}
		}
	}
	for _, join := range extra {
		needed[join] = struct{}{}
	}

	var joins []string
	for join := range needed {
		joins = append(joins, join)
	}
	return joins
}

func ApplyFilters(query *gorm.DB, filters []Filter) *gorm.DB {
	// Group for fields that opt-in to OR behavior
	type key struct{ source, field string }
	eq := map[key][]any{}

	// collect OR-able "="
	for _, f := range filters {
		if f.Operator == "=" || f.Operator == "equals" {
			if meta, ok := resolveMeta(f.Source, f.Field); ok && meta.OrEquals {
				eq[key{f.Source, f.Field}] = append(eq[key{f.Source, f.Field}], f.Value)
			}
		}
	}

	// apply everything else
	for _, f := range filters {
		meta, ok := resolveMeta(f.Source, f.Field)
		if !ok {
			_ = query.AddError(ErrUnknownFilterField)
			return query
		}
		column := meta.Column

		// Special case 1: amount filters on transactions.
		// amount is stored as a positive magnitude; direction holds the sign.
		// Filter by magnitude so the value matches what the grid shows,
		// regardless of income/expense.
		if f.Source == "transactions" && f.Field == "amount" {
			switch f.Operator {
			case "equals", "=":
				query = query.Where("amount = ?", f.Value)
			case "not equals", "<>", "!=":
				query = query.Where("amount <> ?", f.Value)
			case "more than", ">":
				query = query.Where("amount > ?", f.Value)
			case "less than", "<":
				query = query.Where("amount < ?", f.Value)
			case ">=":
				query = query.Where("amount >= ?", f.Value)
			case "<=":
				query = query.Where("amount <= ?", f.Value)
			}
			continue
		}

		// Special case 2: quantity filters on investment trades
		if f.Source == "investment_trades" && f.Field == "quantity" {

			switch f.Operator {
			case "equals", "=":
				query = query.Where("investment_trades.quantity = ?", f.Value)
			case "not equals", "<>", "!=":
				query = query.Where("investment_trades.quantity <> ?", f.Value)
			case "more than", ">":
				query = query.Where("investment_trades.quantity > ?", f.Value)
			case "less than", "<":
				query = query.Where("investment_trades.quantity < ?", f.Value)
			case ">=":
				query = query.Where("investment_trades.quantity >= ?", f.Value)
			case "<=":
				query = query.Where("investment_trades.quantity <= ?", f.Value)
			}
			continue
		}

		switch f.Operator {
		case "equals", "=":
			if meta.OrEquals {
				continue
			}

			col := column
			if meta.FilterColumn != "" {
				col = meta.FilterColumn
			}

			if s := f.Value; reDateOnly.MatchString(s) {
				query = query.Where(col+"::date = ?::date", s)
				break
			}

			if isString(f.Value) {
				query = query.Where(
					fmt.Sprintf("LOWER(%s) = LOWER(?)", asText(column)),
					f.Value,
				)
			} else {
				query = query.Where(column+" = ?", f.Value)
			}

		case "not equals", "<>", "!=":
			if isString(f.Value) {
				query = query.Where(
					fmt.Sprintf("LOWER(%s) <> LOWER(?)", asText(column)),
					f.Value,
				)
			} else {
				query = query.Where(column+" <> ?", f.Value)
			}

		case "contains", "like":
			if isString(f.Value) {
				query = query.Where(
					fmt.Sprintf("LOWER(%s) LIKE LOWER(?)", asText(column)),
					"%"+f.Value+"%",
				)
			} else {
				query = query.Where(
					fmt.Sprintf("LOWER(%s) LIKE LOWER(?)", asText(column)),
					"%"+strings.ToLower(f.Value)+"%",
				)
			}

		case "more than", ">":
			query = query.Where(column+" > ?", f.Value)

		case "less than", "<":
			query = query.Where(column+" < ?", f.Value)

		case ">=":
			if s := f.Value; reDateOnly.MatchString(s) {
				query = query.Where(column+" >= ?::date", s)
				break
			}
			query = query.Where(column+" >= ?", f.Value)

		case "<=":
			if s := f.Value; reDateOnly.MatchString(s) {
				query = query.Where(column+" <= ?::date", s)
				break
			}
			query = query.Where(column+" <= ?", f.Value)

		}
	}

	// apply grouped "=" as one IN per field
	for k, vals := range eq {
		meta, _ := resolveMeta(k.source, k.field)
		col := meta.Column
		if meta.FilterColumn != "" {
			col = meta.FilterColumn
		}
		query = query.Where(col+" IN ?", vals)
	}

	return query
}
