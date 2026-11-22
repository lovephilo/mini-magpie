package provider

const (
	BillingPlan = "plan"
	BillingPAYG = "payg"
)

// BillingOK reports whether s is a billing setting the user may save.
func BillingOK(s string) bool { return s == "" || s == BillingPlan || s == BillingPAYG }

// BillingKind uses the user's setting or identifies a signed-in subscription as a plan.
func (p Provider) BillingKind() string {
	if p.Billing == "" && p.Account != nil {
		return BillingPlan
	}
	return p.Billing
}
