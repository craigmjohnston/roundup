package main

// Heights of the panel's parts in points; TestLayoutMatchesTheRenderedPanel checks them against a rendered panel.
const (
	flyoutWidth        = 380
	flyoutHeight       = 640
	stripHeight        = 58
	footerHeight       = 40
	rowHeight          = 44
	headingHeight      = 28
	bodyPadTop         = 6
	bodyPadBottom      = 8
	dividerHeight      = 1
	noticeHeight       = 30
	noticeSignInHeight = 45
	noticeErrorHeight  = 18
)

// mainHeight is the height left for the body between the strip, any sign-in notices and the footer.
func (s *state) mainHeight() float32 {
	reserved := float32(stripHeight + dividerHeight + dividerHeight + footerHeight)
	for _, id := range s.SignedOutIDs() {
		reserved += s.noticeHeight(id) + dividerHeight
	}
	return max(flyoutHeight-reserved, 2*rowHeight)
}
