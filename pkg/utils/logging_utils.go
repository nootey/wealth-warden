package utils

import (
	"strconv"
	"time"
	"wealth-warden/internal/models"

	"github.com/shopspring/decimal"
)

type Changes struct {
	New map[string]string
	Old map[string]string
}

func (c *Changes) IsEmpty() bool {
	return len(c.New) == 0 && len(c.Old) == 0
}

func InitChanges() *Changes {
	return &Changes{
		New: make(map[string]string),
		Old: make(map[string]string),
	}
}

func CompareChanges(oldV, newV string, obj *Changes, index string) {
	if oldV != newV {
		switch {
		case len(newV) == 0:
			obj.Old[index] = oldV
		case len(oldV) == 0:
			obj.New[index] = newV
		default:
			obj.Old[index] = oldV
			obj.New[index] = newV
		}
	}
}

func CompareDecimalChange(oldV *decimal.Decimal, newV *decimal.Decimal, changes *Changes, key string, places int32) {
	var oldStr, newStr string
	if oldV != nil {
		oldStr = oldV.StringFixed(places)
	}
	if newV != nil {
		newStr = newV.StringFixed(places)
	}
	CompareChanges(oldStr, newStr, changes, key)
}

func CompareDateChange(oldT *time.Time, newT *time.Time, changes *Changes, key string) {
	var oldStr, newStr string
	if oldT != nil {
		t := oldT.UTC()
		oldStr = t.Format("2006-01-02")
	}
	if newT != nil {
		t := newT.UTC()
		newStr = t.Format("2006-01-02")
	}
	CompareChanges(oldStr, newStr, changes, key)
}

func (c *Changes) HasChanges() bool {
	return len(c.New) > 0 || len(c.Old) > 0
}

func (c *Changes) Stamp(index, value string) {
	c.New[index] = value
}

func BalanceUpdateChanges(account *models.Account, change, endBalance decimal.Decimal) *Changes {
	changes := InitChanges()
	CompareChanges("", account.Name, changes, "account")
	CompareChanges("", change.StringFixed(2), changes, "change")
	CompareChanges("", endBalance.Sub(change).StringFixed(2), changes, "start_balance")
	CompareChanges("", endBalance.StringFixed(2), changes, "end_balance")
	CompareChanges("", account.Currency, changes, "currency")
	changes.Stamp("id", strconv.FormatInt(account.ID, 10))
	return changes
}
