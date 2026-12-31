package tiling

// PanelData is the prototype's mock business state for one view. It lives
// outside the layout tree, so hiding a view (Close) never destroys it.
type PanelData struct {
	// Count is how many mock records the view holds.
	Count int
}

// Data is the in-memory business data of the three views. One instance belongs
// to the running application and outlives every close/reopen cycle.
type Data struct {
	panels map[PanelID]PanelData
}

// NewData returns an empty business data store.
func NewData() *Data {
	return &Data{panels: map[PanelID]PanelData{}}
}

// Record appends one mock record to panel and returns its new count. Unknown
// panel IDs are ignored (and return 0) so a bad ID can never invent a view.
func (d *Data) Record(panel PanelID) int {
	if !panel.Known() {
		return 0
	}
	p := d.panels[panel]
	p.Count++
	d.panels[panel] = p
	return p.Count
}

// Get returns the data currently held for panel. Unknown panels have zero data.
func (d *Data) Get(panel PanelID) PanelData {
	if d == nil {
		return PanelData{}
	}
	return d.panels[panel]
}
