package canary

// DescribeHit renders a hit for people, without any value.
func (c Catalogue) DescribeHit(h Hit) string {
	note := ""
	switch h.View {
	case ViewSplit:
		note = c.Text(IDHitViewSplit)
	case ViewPercent:
		note = c.Text(IDHitViewPercent)
	case ViewPercentSplit:
		note = c.Text(IDHitViewBoth)
	}
	return c.Text(IDHitDescribe, h.Kind, h.Ref, h.Form, note)
}
