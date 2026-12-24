package service

import (
	"testing"

	"base-admin/pkg/erpkit/billtype"
)

func TestIsValidCodeRuleType(t *testing.T) {
	excluded := []string{
		billtype.MdmItem,
		billtype.MdmSupplier,
		billtype.MdmCustomer,
		billtype.MdmBom,
		billtype.PurRFQAward,
	}
	for _, bt := range excluded {
		if isValidCodeRuleType(bt) {
			t.Errorf("expected %s to be excluded from code rules", bt)
		}
	}

	valid := []string{
		RuleCodeContract,
		billtype.PurOrder,
		billtype.PurReceive,
		billtype.SalOrder,
		billtype.InvInit,
		billtype.MfgOrder,
	}
	for _, bt := range valid {
		if !isValidCodeRuleType(bt) {
			t.Errorf("expected %s to be valid code rule type", bt)
		}
	}
}

func TestBuiltinParamsValidity(t *testing.T) {
	seen := make(map[string]struct{}, len(builtinParams))
	for _, p := range builtinParams {
		if retiredParamKeys[p.Key] {
			t.Errorf("retired param %s must not appear in builtinParams", p.Key)
		}
		if _, dup := seen[p.Key]; dup {
			t.Errorf("duplicate builtin param key: %s", p.Key)
		}
		seen[p.Key] = struct{}{}
		if err := ValidateParamValue(p.ValueType, p.DefaultVal, p.Options); err != nil {
			t.Errorf("builtin param %s default value %q invalid: %v", p.Key, p.DefaultVal, err)
		}
	}
	required := []string{
		"pur.compare.weight_price",
		"pur.compare.weight_lead",
		"pur.compare.weight_credit",
		"sal.margin.min_rate",
		"sal.order.reserve_on_approve",
		"sal.order.reserve_partial",
	}
	for _, k := range required {
		if _, ok := seen[k]; !ok {
			t.Errorf("expected active param %s to be registered in builtinParams", k)
		}
	}
}
