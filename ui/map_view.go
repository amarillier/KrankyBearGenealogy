package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/jung-kurt/gofpdf"

	"genealogy/store"
)

// MapView displays an interactive map with person locations and life events.
type MapView struct {
	widget.BaseWidget
	store          *store.Store
	window         fyne.Window
	onNavigate     func(personID int64)
	currentPerson  *store.Person
	tileDownloader *TileDownloader

	// Map state
	centerLat float64
	centerLon float64
	zoomLevel int
	mapCanvas *fyne.Container

	// View mode and filters (Phase 5)
	viewMode          string // "person", "all", "descendants", "ancestors"
	filterSurname     string
	filterStartYear   int
	filterEndYear     int
	filterLiving      string // "all", "living", "deceased"
	colorByGeneration bool
	branches          *branchSet // colour by descent from chosen ancestors; nil when off

	// Marker filtering
	showBirths    bool
	showDeaths    bool
	showMarriages bool
	showEvents    bool // Show generic Life Events markers
	showPaths     bool // Show migration paths connecting life events
	markers       []*MapMarker

	// Timeline slider ("as of year" time-lapse filter)
	timelineYear    int
	timelineMinYear int
	timelineMaxYear int

	// Heat map overlay and timeline animation ("Play")
	showHeat      bool
	playing       bool          // true while the animation goroutine runs
	stopAnim      chan struct{} // closed to stop the animation
	settingSlider bool          // true while code (not the user) moves the slider

	// Measure tool (click two points to see the distance between them)
	measureMode   bool
	measurePointA *LatLng
	measurePointB *LatLng

	// Cached projection basis from the most recent render, so a click
	// (which happens outside renderTileGridWithMarkers) can invert the same
	// lat/lng<->pixel projection the render used.
	lastGridMinX   int
	lastGridMinY   int
	lastGridStartX float32
	lastGridStartY float32

	// UI components
	content            *fyne.Container
	controlPanel       *fyne.Container
	zoomInBtn          *widget.Button
	zoomOutBtn         *widget.Button
	zoomLabel          *widget.Label
	statusLabel        *widget.Label
	viewW, viewH       int         // size of the map area, set by mapAreaLayout (0 until first layout)
	geoNoticeBtn       *widget.Button // warns when places in view have no map position
	unlocated          []UnlocatedPlace
	resizeTimer        *time.Timer // debounces redraws while the window is being resized
	loadingLabel       *widget.Label
	markerStatsLabel   *widget.Label
	viewModeSelect     *widget.Select
	surnameEntry       *widget.Entry
	startYearEntry     *widget.Entry
	endYearEntry       *widget.Entry
	livingSelect       *widget.Select
	generationCheck    *widget.Check
	branchLegend       *fyne.Container
	timelineSlider     *widget.Slider
	timelineLabel      *widget.Label
	playBtn            *widget.Button
	heatCheck          *widget.Check
	measureBtn         *widget.Button
	measureStatusLabel *widget.Label
}

// NewMapView creates a new map view window.
func NewMapView(s *store.Store, w fyne.Window, onNavigate func(personID int64)) *MapView {
	mv := &MapView{
		store:             s,
		window:            w,
		onNavigate:        onNavigate,
		tileDownloader:    NewTileDownloader(),
		centerLat:         40.0, // Default center (approximate US center)
		centerLon:         -95.0,
		zoomLevel:         4, // Country-level view
		showBirths:        true,
		showDeaths:        true,
		showMarriages:     true,
		showEvents:        true,
		showPaths:         true, // Show migration paths by default
		viewMode:          "person", // Default to person-specific view
		filterLiving:      "all",    // Show all by default
		filterStartYear:   0,        // No date filter by default
		filterEndYear:     0,
		colorByGeneration: false, // Off by default
	}
	mv.ExtendBaseWidget(mv)
	return mv
}

// CreateRenderer implements fyne.Widget.
func (mv *MapView) CreateRenderer() fyne.WidgetRenderer {
	mv.buildUI()
	return widget.NewSimpleRenderer(mv.content)
}

// buildUI constructs the map view interface.
func (mv *MapView) buildUI() {
	// Map canvas - use NewWithoutLayout for absolute positioning
	mv.loadingLabel = widget.NewLabel("Loading map tiles...")
	bg := canvas.NewRectangle(color.RGBA{R: 200, G: 220, B: 240, A: 255})
	bg.Resize(fyne.NewSize(900, 600))  // Wider to match window
	mv.mapCanvas = container.NewWithoutLayout(bg, container.NewCenter(mv.loadingLabel))
	mv.mapCanvas.Resize(fyne.NewSize(900, 600))  // Set explicit size

	// Control panel
	mv.buildControlPanel()

	// Status bar
	mv.statusLabel = widget.NewLabel("Map View - OpenStreetMap")
	
	// Update status if we have a current person
	if mv.currentPerson != nil {
		if mv.currentPerson.BirthPlace != "" {
			mv.statusLabel.SetText(fmt.Sprintf("Viewing: %s (Born: %s)", 
				formatPersonName(*mv.currentPerson), mv.currentPerson.BirthPlace))
		} else {
			mv.statusLabel.SetText(fmt.Sprintf("Viewing: %s", formatPersonName(*mv.currentPerson)))
		}
	}
	
	mv.geoNoticeBtn = widget.NewButton("", func() { mv.showUnlocatedDialog() })
	mv.geoNoticeBtn.Importance = widget.WarningImportance
	mv.geoNoticeBtn.Hide()
	statusBar := container.NewBorder(nil, nil, nil, mv.geoNoticeBtn, mv.statusLabel)

	// Wrap map canvas in a scroll container to enforce bounds/clipping
	// This prevents map content from rendering outside its area
	mapScroll := container.NewScroll(mv.mapCanvas)
	
	// Main layout - control panel clearly separated from map
	mv.content = container.NewBorder(
		mv.controlPanel,  // Top (controls)
		statusBar,        // Bottom (status)
		nil,              // Left
		nil,              // Right
		container.New(&mapAreaLayout{mv: mv}, mapScroll), // Center: fills all free window space
	)
	
	// Load initial tiles in background
	go mv.loadMapTiles()
}

// buildControlPanel creates the map control toolbar.
func (mv *MapView) buildControlPanel() {
	// Zoom controls
	mv.zoomInBtn = widget.NewButtonWithIcon("", theme.ContentAddIcon(), func() {
		mv.zoomIn()
	})
	mv.zoomInBtn.Importance = widget.LowImportance

	mv.zoomOutBtn = widget.NewButtonWithIcon("", theme.ContentRemoveIcon(), func() {
		mv.zoomOut()
	})
	mv.zoomOutBtn.Importance = widget.LowImportance

	mv.zoomLabel = widget.NewLabel(fmt.Sprintf("Zoom: %d", mv.zoomLevel))

	reloadBtn := widget.NewButton("🔄 Reload", func() {
		mv.markers = nil // Clear marker cache
		mv.refreshMap()
	})
	reloadBtn.Importance = widget.LowImportance

	jumpToEventBtn := widget.NewButton("📍 Jump to Event...", func() {
		mv.showEventListDialog()
	})
	jumpToEventBtn.Importance = widget.LowImportance

	// Pan buttons for map navigation
	panUpBtn := widget.NewButtonWithIcon("", theme.MoveUpIcon(), func() {
		mv.panMap(0, -1) // Pan up
	})
	panUpBtn.Importance = widget.LowImportance
	
	panDownBtn := widget.NewButtonWithIcon("", theme.MoveDownIcon(), func() {
		mv.panMap(0, 1) // Pan down
	})
	panDownBtn.Importance = widget.LowImportance
	
	panLeftBtn := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() {
		mv.panMap(-1, 0) // Pan left
	})
	panLeftBtn.Importance = widget.LowImportance
	
	panRightBtn := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		mv.panMap(1, 0) // Pan right
	})
	panRightBtn.Importance = widget.LowImportance
	
	// Arrange pan buttons in a cross pattern
	panControls := container.NewVBox(
		container.NewHBox(layout.NewSpacer(), panUpBtn, layout.NewSpacer()),
		container.NewHBox(panLeftBtn, panDownBtn, panRightBtn),
	)

	zoomControls := container.NewHBox(
		mv.zoomInBtn,
		mv.zoomOutBtn,
		mv.zoomLabel,
		widget.NewSeparator(),
		panControls,
		layout.NewSpacer(),
		reloadBtn,
		jumpToEventBtn,
	)

	// Marker filter controls with re-center buttons
	showBirthsCheck := widget.NewCheck("🟢 Births", func(checked bool) {
		mv.showBirths = checked
		mv.refreshMap()
	})
	showBirthsCheck.SetChecked(mv.showBirths)
	
	centerBirthBtn := widget.NewButton("Center", func() {
		mv.centerOnEventType("birth")
	})
	centerBirthBtn.Importance = widget.LowImportance

	showDeathsCheck := widget.NewCheck("⚫ Deaths", func(checked bool) {
		mv.showDeaths = checked
		mv.refreshMap()
	})
	showDeathsCheck.SetChecked(mv.showDeaths)
	
	centerDeathBtn := widget.NewButton("Center", func() {
		mv.centerOnEventType("death")
	})
	centerDeathBtn.Importance = widget.LowImportance

	showMarriagesCheck := widget.NewCheck("💒 Marriages", func(checked bool) {
		mv.showMarriages = checked
		mv.refreshMap()
	})
	showMarriagesCheck.SetChecked(mv.showMarriages)
	
	centerMarriageBtn := widget.NewButton("Center", func() {
		mv.centerOnEventType("marriage")
	})
	centerMarriageBtn.Importance = widget.LowImportance

	showPathsCheck := widget.NewCheck("🔀 Migration Paths", func(checked bool) {
		mv.showPaths = checked
		mv.refreshMap()
	})
	showPathsCheck.SetChecked(mv.showPaths)

	showEventsCheck := widget.NewCheck("📅 Life Events", func(checked bool) {
		mv.showEvents = checked
		mv.refreshMap()
	})
	showEventsCheck.SetChecked(mv.showEvents)

	// Measure tool: toggle click-to-measure mode on the map.
	mv.measureStatusLabel = widget.NewLabel("")
	mv.measureBtn = widget.NewButton("📏 Measure", func() {
		mv.measureMode = !mv.measureMode
		mv.measurePointA = nil
		mv.measurePointB = nil
		if mv.measureMode {
			mv.measureBtn.Importance = widget.HighImportance
			mv.measureStatusLabel.SetText("Click a point on the map to start measuring...")
		} else {
			mv.measureBtn.Importance = widget.LowImportance
			mv.measureStatusLabel.SetText("")
		}
		mv.measureBtn.Refresh()
		mv.refreshMap()
	})
	mv.measureBtn.Importance = widget.LowImportance

	filterControls := container.NewHBox(
		widget.NewLabel("Show:"),
		showBirthsCheck,
		centerBirthBtn,
		showDeathsCheck,
		centerDeathBtn,
		showMarriagesCheck,
		centerMarriageBtn,
		showPathsCheck,
		showEventsCheck,
		widget.NewSeparator(),
		mv.measureBtn,
		mv.measureStatusLabel,
	)

	// View mode selector (Phase 5) - wider for better visibility
	mv.viewModeSelect = widget.NewSelect([]string{"Person", "All People", "Descendants", "Ancestors"}, func(value string) {
		switch value {
		case "Person":
			mv.viewMode = "person"
		case "All People":
			mv.viewMode = "all"
		case "Descendants":
			mv.viewMode = "descendants"
		case "Ancestors":
			mv.viewMode = "ancestors"
		}
		// Force reload markers with new view mode
		mv.markers = nil
		mv.refreshMap()
	})
	mv.viewModeSelect.SetSelected("Person")

	mv.generationCheck = widget.NewCheck("Color by Generation", func(checked bool) {
		mv.colorByGeneration = checked
		mv.refreshMap()
	})

	// Filter controls (Phase 5) - use form layout for proper sizing
	mv.surnameEntry = widget.NewEntry()
	mv.surnameEntry.SetPlaceHolder("Surname...")
	mv.surnameEntry.OnChanged = func(value string) {
		mv.filterSurname = value
	}
	mv.surnameEntry.OnSubmitted = func(value string) {
		mv.filterSurname = value
		mv.refreshMap()
	}

	mv.startYearEntry = widget.NewEntry()
	mv.startYearEntry.SetPlaceHolder("From year")
	mv.startYearEntry.OnSubmitted = func(value string) {
		if value == "" {
			mv.filterStartYear = 0
		} else {
			fmt.Sscanf(value, "%d", &mv.filterStartYear)
		}
		mv.refreshMap()
	}

	mv.endYearEntry = widget.NewEntry()
	mv.endYearEntry.SetPlaceHolder("To year")
	mv.endYearEntry.OnSubmitted = func(value string) {
		if value == "" {
			mv.filterEndYear = 0
		} else {
			fmt.Sscanf(value, "%d", &mv.filterEndYear)
		}
		mv.refreshMap()
	}

	mv.livingSelect = widget.NewSelect([]string{"All", "Living", "Deceased"}, func(value string) {
		mv.filterLiving = strings.ToLower(value)
		mv.refreshMap()
	})
	mv.livingSelect.SetSelected("All")

	// Create filter button to apply filters explicitly
	applyFiltersBtn := widget.NewButton("Apply Filters", func() {
		// Explicitly read current values from entry fields before refreshing
		mv.filterSurname = mv.surnameEntry.Text
		if mv.startYearEntry.Text == "" {
			mv.filterStartYear = 0
		} else {
			fmt.Sscanf(mv.startYearEntry.Text, "%d", &mv.filterStartYear)
		}
		if mv.endYearEntry.Text == "" {
			mv.filterEndYear = 0
		} else {
			fmt.Sscanf(mv.endYearEntry.Text, "%d", &mv.filterEndYear)
		}
		
		// Force markers to be reloaded with new filter values
		mv.markers = nil
		mv.refreshMap()
	})
	applyFiltersBtn.Importance = widget.HighImportance

	// Marker statistics label
	mv.markerStatsLabel = widget.NewLabel("")
	mv.markerStatsLabel.TextStyle = fyne.TextStyle{Italic: true}

	// View mode controls in a grid for proper spacing
	viewModeRow := container.NewGridWithColumns(4,
		widget.NewLabel("View:"),
		mv.viewModeSelect,
		mv.generationCheck,
		mv.markerStatsLabel,
	)

	// Branch colouring: choose ancestors; the key shows each branch's colour.
	mv.branchLegend = container.NewHBox()
	mv.updateBranchLegend()
	branchBtn := widget.NewButton("Branches...", func() { mv.showBranchDialog() })
	branchRow := container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Color by:"), branchBtn), nil,
		container.NewHScroll(mv.branchLegend))

	// Filter controls in a grid for proper spacing and wider fields
	filterRow := container.NewGridWithColumns(8,
		widget.NewLabel("Surname:"),
		mv.surnameEntry,
		widget.NewLabel("Years:"),
		mv.startYearEntry,
		widget.NewLabel("-"),
		mv.endYearEntry,
		widget.NewLabel("Status:"),
		mv.livingSelect,
	)
	
	// Filter action row
	filterActionRow := container.NewHBox(
		applyFiltersBtn,
		layout.NewSpacer(),
	)

	// Timeline slider: time-lapse the map to only show events up to a
	// given year. Range is populated once markers load (updateTimelineRange).
	mv.timelineLabel = widget.NewLabel("As of: —")
	mv.timelineSlider = widget.NewSlider(1900, 2026)
	mv.timelineSlider.Step = 1
	mv.timelineSlider.OnChanged = func(v float64) {
		mv.timelineLabel.SetText(fmt.Sprintf("As of: %d", int(v)))
		// The user grabbing the slider takes over from a running animation.
		if mv.playing && !mv.settingSlider {
			mv.stopAnimation()
		}
	}
	mv.timelineSlider.OnChangeEnded = func(v float64) {
		mv.timelineYear = int(v)
		mv.refreshMap()
	}

	// Play animates the timeline forward year by year: markers appear, paths
	// grow and (with the heat map on) hot spots build up as the years pass.
	mv.playBtn = widget.NewButton("▶ Play", func() {
		if mv.playing {
			mv.stopAnimation()
		} else {
			mv.startAnimation()
		}
	})
	mv.playBtn.Importance = widget.LowImportance

	mv.heatCheck = widget.NewCheck("🔥 Heat Map", func(checked bool) {
		mv.showHeat = checked
		mv.refreshMap()
	})
	mv.heatCheck.SetChecked(mv.showHeat)

	timelineRow := container.NewBorder(
		nil, nil,
		container.NewHBox(widget.NewLabel("Timeline:"), mv.playBtn, mv.heatCheck),
		mv.timelineLabel,
		mv.timelineSlider,
	)

	// Export button
	exportBtn := widget.NewButtonWithIcon("Export...", theme.DocumentSaveIcon(), func() {
		mv.showExportDialog()
	})
	exportBtn.Importance = widget.LowImportance

	// Map cache button
	cacheBtn := widget.NewButtonWithIcon("Cache", theme.StorageIcon(), func() {
		mv.showTileCacheDialog()
	})
	cacheBtn.Importance = widget.LowImportance

	// Help button
	helpBtn := widget.NewButtonWithIcon("Help", theme.HelpIcon(), func() {
		mv.showHelp()
	})
	helpBtn.Importance = widget.LowImportance

	// Close button - close the window
	closeBtn := widget.NewButtonWithIcon("Close", theme.CancelIcon(), func() {
		if mv.window != nil {
			mv.window.Close()
		}
	})
	closeBtn.Importance = widget.LowImportance

	// Assemble control panel with clear separation and better layout
	// Row 1: Zoom and marker controls with buttons at the end
	// Each row scrolls sideways when the window is narrower than its controls,
	// so the window can be shrunk to fit a laptop display. Export/Help/Close
	// stay pinned at the right.
	row1 := container.NewBorder(
		nil, nil,
		nil,
		container.NewHBox(exportBtn, cacheBtn, helpBtn, closeBtn),
		container.NewHScroll(container.NewHBox(zoomControls, widget.NewSeparator(), filterControls)),
	)
	
	// Row 2: View mode selection
	row2 := container.NewVBox(container.NewHScroll(viewModeRow), branchRow)
	
	// Row 3: Filters
	row3 := container.NewBorder(
		nil, nil,
		nil,
		filterActionRow,
		container.NewHScroll(filterRow),
	)

	// Assemble all rows with background color for visibility
	mv.controlPanel = container.NewVBox(
		row1,
		widget.NewSeparator(),
		row2,
		widget.NewSeparator(),
		row3,
		widget.NewSeparator(),
		timelineRow,
		widget.NewSeparator(), // Bottom separator to clearly separate from map
	)
}

// zoomIn increases the zoom level.
func (mv *MapView) zoomIn() {
	if mv.zoomLevel < 18 { // Max zoom
		mv.zoomLevel++
		mv.zoomLabel.SetText(fmt.Sprintf("Zoom: %d", mv.zoomLevel))
		mv.refreshMap()
	}
}

// zoomOut decreases the zoom level.
func (mv *MapView) zoomOut() {
	if mv.zoomLevel > 1 { // Min zoom
		mv.zoomLevel--
		mv.zoomLabel.SetText(fmt.Sprintf("Zoom: %d", mv.zoomLevel))
		mv.refreshMap()
	}
}

// panMap shifts the map center by a fraction of the viewport.
// dx and dy are direction multipliers (-1, 0, or 1).
func (mv *MapView) panMap(dx, dy int) {
	// Calculate pan distance based on zoom level
	// At each zoom level, moving by 1/4 of the viewport feels natural
	n := math.Pow(2, float64(mv.zoomLevel))
	degreesPerTile := 360.0 / n
	
	// Pan by approximately 1/2 of visible area
	panFactor := 0.5
	
	// Update longitude (wraps around at ±180)
	mv.centerLon += float64(dx) * degreesPerTile * panFactor
	for mv.centerLon > 180 {
		mv.centerLon -= 360
	}
	for mv.centerLon < -180 {
		mv.centerLon += 360
	}
	
	// Update latitude (clamped to ±85 for Mercator projection)
	// Up (dy < 0) moves the view north, like dragging a flat map. One tile is
	// 360/n degrees of longitude but only 360/n * cos(lat) of latitude
	// (Mercator), so scale the step to keep the pan distance consistent.
	mv.centerLat -= float64(dy) * degreesPerTile * math.Cos(mv.centerLat*math.Pi/180) * panFactor
	if mv.centerLat > 85 {
		mv.centerLat = 85
	}
	if mv.centerLat < -85 {
		mv.centerLat = -85
	}
	
	// Refresh map
	mv.refreshMap()
}

// startAnimation plays the timeline forward from its current year (or from
// the start, if it is already at the end) to the latest year, one year per
// step, redrawing the map each time. The whole run takes roughly 15 seconds
// however long the family history is.
func (mv *MapView) startAnimation() {
	if mv.playing {
		return
	}
	if mv.markers == nil {
		mv.loadMarkers()
	}
	if mv.timelineMaxYear <= mv.timelineMinYear {
		return // nothing dated to animate
	}

	year := mv.timelineYear
	if year >= mv.timelineMaxYear || year < mv.timelineMinYear {
		year = mv.timelineMinYear
	}
	minYear, maxYear := mv.timelineMinYear, mv.timelineMaxYear

	interval := animationInterval(maxYear - minYear)
	stop := make(chan struct{})
	mv.stopAnim = stop
	mv.playing = true
	mv.playBtn.SetText("⏸ Pause")

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			y := year
			fyne.Do(func() {
				mv.timelineYear = y
				mv.settingSlider = true
				mv.timelineSlider.SetValue(float64(y))
				mv.settingSlider = false
			})
			mv.loadMapTiles() // redraws on the UI thread; cached tiles make this quick

			if year >= maxYear {
				break
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			year++
		}
		// Reached the end: only reset the button if we weren't stopped meanwhile.
		select {
		case <-stop:
		default:
			fyne.Do(func() { mv.stopAnimation() })
		}
	}()
}

// stopAnimation halts a running timeline animation, leaving the map at the
// year it reached. Safe to call when nothing is playing. UI thread only.
func (mv *MapView) stopAnimation() {
	if !mv.playing {
		return
	}
	mv.playing = false
	if mv.stopAnim != nil {
		close(mv.stopAnim)
		mv.stopAnim = nil
	}
	if mv.playBtn != nil {
		mv.playBtn.SetText("▶ Play")
	}
}

// animationInterval picks the time between animation steps so a run over the
// given number of years lasts about 15 seconds, within sensible limits.
func animationInterval(years int) time.Duration {
	if years < 1 {
		years = 1
	}
	d := 15 * time.Second / time.Duration(years)
	if d < 60*time.Millisecond {
		d = 60 * time.Millisecond
	}
	if d > 500*time.Millisecond {
		d = 500 * time.Millisecond
	}
	return d
}

// mapPixel converts a lat/lng to a pixel position in the same projection used
// for tiles and markers, given the tile grid's origin tile and screen offset.
func (mv *MapView) mapPixel(lat, lng float64, minX, minY int, gridStartX, gridStartY float32) (float64, float64) {
	const tileSize = 256
	tc := LatLngToTile(lat, lng, mv.zoomLevel)
	off := latLngToTilePixelOffset(lat, lng, mv.zoomLevel)
	x := float64(gridStartX) + float64((tc.X-minX)*tileSize) + float64(off.X)
	y := float64(gridStartY) + float64((tc.Y-minY)*tileSize) + float64(off.Y)
	return x, y
}

// heatOverlay builds the heat map image for the given markers, sized and
// positioned to cover the map canvas. Returns nil when there is nothing to show.
func (mv *MapView) heatOverlay(markers []*MapMarker, minX, minY int, gridStartX, gridStartY, width, height float32) fyne.CanvasObject {
	if len(markers) == 0 {
		return nil
	}
	pts := make([]heatPoint, 0, len(markers))
	for _, m := range markers {
		x, y := mv.mapPixel(m.Latitude, m.Longitude, minX, minY, gridStartX, gridStartY)
		pts = append(pts, heatPoint{X: x, Y: y})
	}
	w, h := int(width), int(height)
	img := canvas.NewImageFromImage(renderHeatmap(pts, w, h, heatRadiusFor(w)))
	img.FillMode = canvas.ImageFillStretch
	img.ScaleMode = canvas.ImageScaleSmooth
	img.Resize(fyne.NewSize(width, height))
	img.Move(fyne.NewPos(0, 0))
	return img
}

// refreshMap redraws the map with current settings.
func (mv *MapView) refreshMap() {
	// Update status label if it exists (may not exist during initial UI building)
	if mv.statusLabel != nil {
		mv.statusLabel.SetText(fmt.Sprintf("Center: %.4f, %.4f | Zoom: %d", mv.centerLat, mv.centerLon, mv.zoomLevel))
	}
	// Load tiles in background
	go mv.loadMapTiles()
}

// centerOnEventType re-centers the map on a specific event type marker for the current person.
func (mv *MapView) centerOnEventType(eventType string) {
	// Load markers if not loaded yet
	if mv.markers == nil {
		mv.loadMarkers()
	}
	
	// Convert string to MarkerType
	var targetType MarkerType
	var eventName string
	switch eventType {
	case "birth":
		targetType = MarkerBirth
		eventName = "birth"
	case "death":
		targetType = MarkerDeath
		eventName = "death"
	case "marriage":
		targetType = MarkerMarriage
		eventName = "marriage"
	default:
		return
	}
	
	// Find the marker for this event type
	var targetMarker *MapMarker
	for _, marker := range mv.markers {
		if marker.Type == targetType {
			targetMarker = marker
			break
		}
	}
	
	if targetMarker == nil {
		// Show message that this event has no location
		dialog.ShowInformation("No Location", 
			fmt.Sprintf("No location information available for %s event.", eventName),
			mv.window)
		return
	}
	
	// Update center to this marker's location
	mv.centerLat = targetMarker.Latitude
	mv.centerLon = targetMarker.Longitude

	// Refresh the map to show the new center
	mv.refreshMap()
}

// centerOnMarker recenters (and, if zoomed out too far to make a single
// event obvious, zooms in on) the given marker's location.
func (mv *MapView) centerOnMarker(marker *MapMarker) {
	mv.centerLat = marker.Latitude
	mv.centerLon = marker.Longitude
	if mv.zoomLevel < 8 {
		mv.zoomLevel = 8
		if mv.zoomLabel != nil {
			mv.zoomLabel.SetText(fmt.Sprintf("Zoom: %d", mv.zoomLevel))
		}
	}
	mv.refreshMap()
}

// eventMarkerLabel formats a marker for display in the "Jump to Event" list.
func eventMarkerLabel(m *MapMarker) string {
	style := GetMarkerStyle(m.Type)

	typeLabel := m.EventLabel
	switch m.Type {
	case MarkerBirth:
		typeLabel = "Birth"
	case MarkerDeath:
		typeLabel = "Death"
	case MarkerMarriage:
		typeLabel = "Marriage"
		if m.SpouseName != "" {
			typeLabel = fmt.Sprintf("Marriage to %s", m.SpouseName)
		}
	case MarkerCurrentAddress:
		typeLabel = "Current Address"
	}

	date := m.EventDate
	if date == "" {
		date = "Unknown date"
	}
	return fmt.Sprintf("%s  %s — %s — %s", style.Symbol, typeLabel, date, m.Place)
}

// showEventListDialog lists every geocoded event for the current person
// (birth, death, marriages, and life events) and recenters/zooms the map on
// whichever one is clicked - makes it obvious the feature exists and lets
// the user jump straight to an event even if its marker is hard to spot at
// the current zoom level.
func (mv *MapView) showEventListDialog() {
	if mv.currentPerson == nil {
		dialog.ShowInformation("No Person Selected", "Select a person to see their events.", mv.window)
		return
	}

	markers, err := GetMarkersForPerson(mv.store, mv.currentPerson.ID)
	if err != nil {
		dialog.ShowError(fmt.Errorf("Failed to load events: %w", err), mv.window)
		return
	}
	if len(markers) == 0 {
		dialog.ShowInformation("No Events", "No geocoded events found for this person yet.", mv.window)
		return
	}

	sort.Slice(markers, func(i, j int) bool {
		return parseDateForSort(markers[i].EventDate).Before(parseDateForSort(markers[j].EventDate))
	})

	var eventDialog dialog.Dialog
	list := container.NewVBox()
	for _, marker := range markers {
		m := marker
		btn := widget.NewButton(eventMarkerLabel(m), func() {
			eventDialog.Hide()
			mv.centerOnMarker(m)
		})
		btn.Alignment = widget.ButtonAlignLeading
		list.Add(btn)
	}

	scroll := container.NewVScroll(list)
	scroll.SetMinSize(fyne.NewSize(420, 400))

	eventDialog = dialog.NewCustom("Jump to Event", "Close", scroll, mv.window)
	eventDialog.Resize(fyne.NewSize(460, 500))
	eventDialog.Show()
}

// loadMapTiles downloads and renders map tiles for the current view.
// This runs in a goroutine, so all UI updates must use fyne.Do().
func (mv *MapView) loadMapTiles() {
	// Safety check
	if mv.zoomLevel < 1 || mv.zoomLevel > 18 {
		return
	}
	
	// Update loading label on UI thread
	if mv.loadingLabel != nil {
		fyne.Do(func() {
			mv.loadingLabel.SetText("Loading map tiles...")
		})
	}
	
	// Calculate viewport size (approximation based on window size)
	viewportWidth, viewportHeight := mv.viewportSize()
	viewportWidth += 256 // a spare tile's worth, so edges never show a gap
	viewportHeight += 256
	
	// Get visible tiles
	tiles := GetVisibleTiles(mv.centerLat, mv.centerLon, mv.zoomLevel, viewportWidth, viewportHeight)
	
	// Safety check
	if len(tiles) == 0 {
		if mv.loadingLabel != nil {
			fyne.Do(func() {
				mv.loadingLabel.SetText("No tiles to load")
			})
		}
		return
	}
	
	// Download tiles (max 3 concurrent to respect OSM usage policy)
	// This is the heavy I/O work that happens in background
	tileImages, err := mv.tileDownloader.DownloadTiles(tiles, 3)
	
	// Check for network connectivity issues
	if err != nil {
		fyne.Do(func() {
			if mv.loadingLabel != nil {
				mv.loadingLabel.SetText("No internet connection")
			}
			// Create dialog with callback to close map window when dismissed
			d := dialog.NewInformation("Map Unavailable",
				"Map tiles could not be loaded.\n\n"+
				"This feature requires an active internet connection to download map data from OpenStreetMap.\n\n"+
				"Please check your network connection and try again.",
				mv.window)
			d.SetOnClosed(func() {
				// Close the map window when user dismisses the dialog
				mv.window.Close()
			})
			d.Show()
		})
		return
	}
	
	// Update UI on main thread
	fyne.Do(func() {
		// Build tile grid with markers
		mv.renderTileGridWithMarkers(tiles, tileImages)
		
		if mv.loadingLabel != nil {
			markerCount := 0
			if mv.markers != nil {
				markerCount = len(mv.markers)
			}
			mv.loadingLabel.SetText(fmt.Sprintf("Loaded %d tiles, %d markers", len(tileImages), markerCount))
		}
	})
}

// renderTileGridWithMarkers arranges tiles and markers in a grid layout.
func (mv *MapView) renderTileGridWithMarkers(tiles []MapTile, tileImages map[string]*canvas.Image) {
	if len(tileImages) == 0 {
		// No tiles loaded
		bg := canvas.NewRectangle(color.RGBA{R: 200, G: 220, B: 240, A: 255})
		bg.Resize(fyne.NewSize(float32(mv.viewW), float32(mv.viewH)))
		mv.mapCanvas.Objects = []fyne.CanvasObject{
			bg,
			container.NewCenter(widget.NewLabel("Failed to load map tiles")),
		}
		mv.mapCanvas.Refresh()
		return
	}
	
	const tileSize = 256
	minX, _, minY, _ := calculateTileBounds(tiles)
	
	// Calculate marker's position in tile coordinate system
	centerTileCoord := LatLngToTile(mv.centerLat, mv.centerLon, mv.zoomLevel)
	centerPixelOffset := latLngToTilePixelOffset(mv.centerLat, mv.centerLon, mv.zoomLevel)
	
	// Marker position relative to tile grid origin (minX, minY)
	markerRelX := float32((centerTileCoord.X - minX) * tileSize) + centerPixelOffset.X
	markerRelY := float32((centerTileCoord.Y - minY) * tileSize) + centerPixelOffset.Y
	
	// We want the marker centered in the viewport
	vw, vh := mv.viewportSize()
	// Position the tile grid so marker ends up there
	gridStartX := float32(vw)/2 - markerRelX
	gridStartY := float32(vh)/2 - markerRelY

	// Cache the projection basis so a click (which happens outside this
	// function, after this render) can be converted back to lat/lng.
	mv.lastGridMinX = minX
	mv.lastGridMinY = minY
	mv.lastGridStartX = gridStartX
	mv.lastGridStartY = gridStartY

	// Canvas fills the map area (follows the window size)
	canvasWidth := float32(vw)
	canvasHeight := float32(vh)

	// Create grid container
	gridObjects := make([]fyne.CanvasObject, 0)

	// Add sized background, wrapped so clicks on empty map area can be
	// captured (used by the measure tool).
	bg := canvas.NewRectangle(color.RGBA{R: 200, G: 220, B: 240, A: 255})
	bg.Resize(fyne.NewSize(canvasWidth, canvasHeight))
	clickCatcher := newMapClickCatcher(bg, mv.handleMapClick)
	// The catcher is a widget.BaseWidget, not a plain canvas object - its own
	// hit-region defaults to zero size until explicitly resized/moved (the
	// inner rectangle's own Resize above doesn't propagate to the wrapper).
	clickCatcher.Resize(fyne.NewSize(canvasWidth, canvasHeight))
	clickCatcher.Move(fyne.NewPos(0, 0))
	gridObjects = append(gridObjects, clickCatcher)
	
	// Add tiles
	for _, tile := range tiles {
		key := fmt.Sprintf("%d-%d-%d", tile.Zoom, tile.X, tile.Y)
		img, ok := tileImages[key]
		if !ok {
			continue
		}
		
		// Calculate position relative to tile grid origin
		gridX := tile.X - minX
		gridY := tile.Y - minY
		
		// Position the tile starting from gridStart (0,0)
		tileX := gridStartX + float32(gridX*tileSize)
		tileY := gridStartY + float32(gridY*tileSize)
		img.Resize(fyne.NewSize(tileSize, tileSize))
		img.Move(fyne.NewPos(tileX, tileY))
		gridObjects = append(gridObjects, img)
	}
	
	// Load markers if not loaded yet
	if mv.markers == nil {
		mv.loadMarkers()
	}
	
	// Filter markers based on user preferences
	filteredMarkers := mv.filterMarkers()
	
	// Heat map overlay: density of the markers currently shown, over the tiles
	// but underneath paths and markers.
	if mv.showHeat {
		if heat := mv.heatOverlay(filteredMarkers, minX, minY, gridStartX, gridStartY, canvasWidth, canvasHeight); heat != nil {
			gridObjects = append(gridObjects, heat)
		}
	}

	// Draw migration paths if enabled (before markers so paths appear underneath)
	if mv.showPaths {
		pathObjects := mv.drawMigrationPaths(mv.filterMarkersAt(false), minX, minY, gridStartX, gridStartY, tileSize)
		gridObjects = append(gridObjects, pathObjects...)
	}
	
	// Add markers using the same coordinate system as tiles
	for _, marker := range filteredMarkers {
		// Capture marker in closure
		m := marker
		
		// Convert lat/lng to tile coordinates
		tileCoord := LatLngToTile(m.Latitude, m.Longitude, mv.zoomLevel)
		pixelOffset := latLngToTilePixelOffset(m.Latitude, m.Longitude, mv.zoomLevel)
		
		// Calculate position: tiles start at gridStart, so marker is offset from that
		markerX := gridStartX + float32((tileCoord.X - minX) * tileSize) + pixelOffset.X - 10  // -10 to center 20x20 marker
		markerY := gridStartY + float32((tileCoord.Y - minY) * tileSize) + pixelOffset.Y - 10
		
		// Create marker widget with optional generation coloring (Phase 5).
		// While the measure tool is active, tapping a marker registers a
		// measure point at its exact coordinates instead of opening its
		// popup - otherwise there'd be no way to measure to/from a pin
		// without clicking just off it.
		onTap := func() {
			if mv.measureMode {
				mv.registerMeasurePoint(m.Latitude, m.Longitude)
				return
			}
			mv.showMarkerPopup(m)
		}
		var markerWidget fyne.CanvasObject
		if mv.branches.Active() {
			markerWidget = CreateBranchMarkerWidget(mv.branches.ColourFor(m.PersonID), onTap)
		} else {
			markerWidget = CreateMarkerWidget(m, onTap, mv.colorByGeneration)
		}
		
		// Position marker
		markerWidget.Resize(fyne.NewSize(20, 20))
		markerWidget.Move(fyne.NewPos(markerX, markerY))
		
		gridObjects = append(gridObjects, markerWidget)
	}

	// Draw the measure tool overlay (points + distance line), on top of
	// markers so it stays visible.
	measureObjects := mv.drawMeasureOverlay(minX, minY, gridStartX, gridStartY)
	gridObjects = append(gridObjects, measureObjects...)

	// Set canvas size to fit all tiles
	mv.mapCanvas.Resize(fyne.NewSize(canvasWidth, canvasHeight))
	
	// Update canvas objects
	mv.mapCanvas.Objects = gridObjects
	mv.mapCanvas.Refresh()
}

// loadMarkers loads markers based on view mode and filters (Phase 5).
func (mv *MapView) loadMarkers() {
	var markers []*MapMarker
	var err error

	// Load markers based on view mode
	switch mv.viewMode {
	case "person":
		// Show only current person's markers
		if mv.currentPerson != nil {
			markers, err = GetMarkersForPerson(mv.store, mv.currentPerson.ID)
		}
	case "all":
		// Show all markers
		markers, err = GetAllMarkers(mv.store)
	case "descendants":
		// Show descendants of current person
		if mv.currentPerson != nil {
			markers, err = GetMarkersForDescendants(mv.store, mv.currentPerson.ID)
		}
	case "ancestors":
		// Show ancestors of current person
		if mv.currentPerson != nil {
			markers, err = GetMarkersForAncestors(mv.store, mv.currentPerson.ID)
		}
	default:
		// Fallback to person mode
		if mv.currentPerson != nil {
			markers, err = GetMarkersForPerson(mv.store, mv.currentPerson.ID)
		}
	}

	if err != nil {
		return
	}

	// Apply filters (Phase 5)
	filtered := make([]*MapMarker, 0)
	for _, marker := range markers {
		// Apply surname filter
		if mv.filterSurname != "" {
			personNameLower := strings.ToLower(marker.PersonName)
			surnameLower := strings.ToLower(mv.filterSurname)
			if !strings.Contains(personNameLower, surnameLower) {
				continue
			}
		}

		// Apply date range filter
		if mv.filterStartYear > 0 || mv.filterEndYear > 0 {
			// Extract year from event date (handles formats like "25 Jun 2015", "2015", etc.)
			eventYear := extractYearFromDate(marker.EventDate)
			
			// Only apply filter if we successfully parsed a year (> 100 to avoid parsing day/month as year)
			if eventYear > 100 {
				if mv.filterStartYear > 0 && eventYear < mv.filterStartYear {
					continue
				}
				if mv.filterEndYear > 0 && eventYear > mv.filterEndYear {
					continue
				}
			}
		}

		// Apply living status filter
		if mv.filterLiving != "all" {
			person, err := mv.store.GetPersonByID(marker.PersonID)
			if err != nil {
				continue
			}
			
			isLiving := person.DeathDate == ""
			if mv.filterLiving == "living" && !isLiving {
				continue
			}
			if mv.filterLiving == "deceased" && isLiving {
				continue
			}
		}

		filtered = append(filtered, marker)
	}

	// Calculate generations if color-coding is enabled (Phase 5)
	if mv.colorByGeneration && mv.currentPerson != nil {
		CalculateGenerations(mv.store, filtered, mv.currentPerson.ID)
	}

	mv.markers = filtered

	// Update the timeline slider's range to span the currently loaded
	// markers, defaulting to "show everything" (the latest year).
	mv.updateTimelineRange()

	// Update marker statistics
	mv.updateMarkerStats()

	// Warn about places in this view that couldn't be drawn (not geocoded yet / not found)
	mv.updateUnlocatedNotice()
}

// updateTimelineRange recomputes the timeline slider's min/max years from
// mv.markers and keeps mv.timelineYear defaulted to "show everything" unless
// the user has already narrowed it within the new range.
func (mv *MapView) updateTimelineRange() {
	minYear, maxYear := 0, 0
	for _, m := range mv.markers {
		year := extractYearFromDate(m.EventDate)
		if year <= 100 {
			continue
		}
		if minYear == 0 || year < minYear {
			minYear = year
		}
		if year > maxYear {
			maxYear = year
		}
	}
	if maxYear == 0 {
		// No dated markers loaded - fall back to a sensible default range.
		minYear, maxYear = 1900, 2026
	}

	mv.timelineMinYear = minYear
	mv.timelineMaxYear = maxYear
	if mv.timelineYear == 0 || mv.timelineYear > maxYear || mv.timelineYear < minYear {
		mv.timelineYear = maxYear
	}

	if mv.timelineSlider != nil {
		mv.timelineSlider.Min = float64(minYear)
		mv.timelineSlider.Max = float64(maxYear)
		mv.timelineSlider.Value = float64(mv.timelineYear)
		mv.timelineSlider.Refresh()
	}
	if mv.timelineLabel != nil {
		mv.timelineLabel.SetText(fmt.Sprintf("As of: %d", mv.timelineYear))
	}
}

// updateMarkerStats counts and displays marker statistics.
func (mv *MapView) updateMarkerStats() {
	birthCount := 0
	deathCount := 0
	marriageCount := 0
	eventCount := 0

	for _, marker := range mv.markers {
		switch marker.Type {
		case MarkerBirth:
			birthCount++
		case MarkerDeath:
			deathCount++
		case MarkerMarriage:
			marriageCount++
		case MarkerEvent:
			eventCount++
		}
	}

	// Update label on UI thread
	if mv.markerStatsLabel != nil {
		statsText := fmt.Sprintf("Births: %d | Deaths: %d | Marriages: %d | Events: %d", birthCount, deathCount, marriageCount, eventCount)
		fyne.Do(func() {
			mv.markerStatsLabel.SetText(statsText)
		})
	}
}

// filterMarkers filters markers based on user preferences.
func (mv *MapView) filterMarkers() []*MapMarker {
	return mv.filterMarkersAt(true)
}

// filterMarkersAt is filterMarkers with the timeline slider optionally
// ignored. Migration paths use the untimed list so they can grow gradually
// between their start and end years while the timeline plays.
func (mv *MapView) filterMarkersAt(applyTimeline bool) []*MapMarker {
	filtered := []*MapMarker{}
	
	for _, marker := range mv.markers {
		include := false
		switch marker.Type {
		case MarkerBirth:
			include = mv.showBirths
		case MarkerDeath:
			include = mv.showDeaths
		case MarkerMarriage:
			include = mv.showMarriages
		case MarkerCurrentAddress:
			include = mv.showBirths // Show with births (same green color)
		case MarkerEvent:
			include = mv.showEvents
		}
		
		// Timeline slider: only show events on or before the selected year.
		// Markers with an unparseable date are always shown (tolerant, same
		// as the date-range filter in loadMarkers).
		if include && applyTimeline && mv.timelineYear > 0 {
			year := extractYearFromDate(marker.EventDate)
			if year > 100 && year > mv.timelineYear {
				include = false
			}
		}

		if include {
			filtered = append(filtered, marker)
		}
	}

	return filtered
}

// Note: extractYearFromDate is defined in advanced_search.go

// latLngToTilePixelOffset calculates the pixel offset within a tile for a given lat/lng.
// Returns values in range [0, 256) for both X and Y.
func latLngToTilePixelOffset(lat, lng float64, zoom int) fyne.Position {
	const tileSize = 256
	n := math.Pow(2.0, float64(zoom))
	
	// Calculate tile coordinates (as floats)
	tileX := (lng + 180.0) / 360.0 * n
	latRad := lat * math.Pi / 180.0
	tileY := (1.0 - math.Log(math.Tan(latRad)+1.0/math.Cos(latRad))/math.Pi) / 2.0 * n
	
	// Get fractional part (position within tile)
	fracX := tileX - math.Floor(tileX)
	fracY := tileY - math.Floor(tileY)
	
	// Convert to pixel offset within tile
	pixelX := fracX * tileSize
	pixelY := fracY * tileSize
	
	return fyne.NewPos(float32(pixelX), float32(pixelY))
}

// showMarkerPopup shows details about a marker when clicked.
func (mv *MapView) showMarkerPopup(marker *MapMarker) {
	var message string
	
	// Calculate age at event if possible
	var ageText string
	if marker.Type != MarkerBirth && marker.EventDate != "" {
		if person, err := mv.store.GetPersonByID(marker.PersonID); err == nil && person.BirthDate != "" {
			if age := calculateAgeAtEvent(person.BirthDate, marker.EventDate); age >= 0 {
				ageText = fmt.Sprintf("\nAge: %d years", age)
			}
		}
	}
	
	switch marker.Type {
	case MarkerBirth:
		message = fmt.Sprintf("Birth of %s\n\nDate: %s\nPlace: %s",
			marker.PersonName, marker.EventDate, marker.Place)
	case MarkerDeath:
		message = fmt.Sprintf("Death of %s\n\nDate: %s\nPlace: %s%s",
			marker.PersonName, marker.EventDate, marker.Place, ageText)
	case MarkerMarriage:
		message = fmt.Sprintf("Marriage\n\n%s\n& %s\n\nDate: %s\nPlace: %s%s",
			marker.PersonName, marker.SpouseName, marker.EventDate, marker.Place, ageText)
	case MarkerCurrentAddress:
		message = fmt.Sprintf("Current Address\n\n%s\n\nLocation: %s\n\nStatus: Living",
			marker.PersonName, marker.Place)
	case MarkerEvent:
		dateText := marker.EventDate
		if marker.EventDateEnd != "" {
			dateText = fmt.Sprintf("%s – %s", marker.EventDate, marker.EventDateEnd)
		}
		message = fmt.Sprintf("%s\n\n%s\n\nDate: %s\nPlace: %s",
			marker.EventLabel, marker.PersonName, dateText, marker.Place)
	}
	
	msgLabel := widget.NewLabel(message)
	msgLabel.Wrapping = fyne.TextWrapWord

	var popup dialog.Dialog
	viewPersonBtn := widget.NewButton("View Person", func() {
		popup.Hide()
		mv.onNavigate(marker.PersonID)
		// Update window title
		if person, err := mv.store.GetPersonByID(marker.PersonID); err == nil {
			mv.window.SetTitle(fmt.Sprintf("Map View - %s", formatPersonName(*person)))
			mv.SetPersonFocus(person)
		}
	})
	viewPersonBtn.Importance = widget.HighImportance
	// Street View shows today's imagery of the location, which is handy for
	// seeing where a family home or church stood
	streetViewBtn := widget.NewButton("🛣 Street View", func() {
		openOnlineSearch(streetViewURL(marker.Latitude, marker.Longitude), mv.window)
	})

	popup = dialog.NewCustom("Life Event", "Close",
		container.NewVBox(msgLabel, container.NewHBox(viewPersonBtn, streetViewBtn)), mv.window)
	popup.Show()
}

// calculateTileBounds finds the min/max X/Y from a list of tiles.
func calculateTileBounds(tiles []MapTile) (minX, maxX, minY, maxY int) {
	if len(tiles) == 0 {
		return 0, 0, 0, 0
	}
	
	minX, maxX = tiles[0].X, tiles[0].X
	minY, maxY = tiles[0].Y, tiles[0].Y
	
	for _, tile := range tiles[1:] {
		if tile.X < minX {
			minX = tile.X
		}
		if tile.X > maxX {
			maxX = tile.X
		}
		if tile.Y < minY {
			minY = tile.Y
		}
		if tile.Y > maxY {
			maxY = tile.Y
		}
	}
	
	return minX, maxX, minY, maxY
}

// SetCenter updates the map center coordinates.
func (mv *MapView) SetCenter(lat, lon float64) {
	mv.centerLat = lat
	mv.centerLon = lon
	mv.refreshMap()
}

// showHelp displays map view help dialog.
func (mv *MapView) showHelp() {
	helpText := `Map View Help

🗺️ Map Controls:
  • Zoom In/Out: Use + and - buttons
  • Pan: Use the arrow buttons
  • Markers: Click to view person details

📍 Marker Types:
  • 🟢 Green: Birth locations / current address (living)
  • ⚫ Gray: Death locations
  • 💒 Pink: Marriage locations
  • 🔀 Migration Paths: each person's journey - birth, marriages, life
    events and moves in date order, to death or current address,
    with arrows showing the direction of travel

🔍 Filters:
  • Toggle checkboxes to show/hide event types
  • View: Person / All People / Descendants / Ancestors
  • Surname, year range, and living-status filters

🎨 Color by Branch:
  • "Branches..." colors pins and journeys by which chosen ancestor each
    person descends from - useful when most people share one surname
  • Pick presets (parents, grandparents, great-grandparents) or search
    the focus person's ancestors by name; up to 8 branches
  • Someone descending from several chosen ancestors (cousins who
    married) is shown in black; people from none (married in) in grey
  • A color key appears under the view controls, and is stamped on
    exported GIFs and PNGs

⏳ Timeline Slider:
  • Drag to a year to show only events on or before that year -
    a time-lapse of the family's geographic footprint
  • Try it: open Map View → View: Descendants, focus on
    Elya Yelnats (from the demo database), keep Migration Paths
    checked, then drag the Timeline slider forward from 1850.
    You'll see his birth in Riga, Latvia; his 1875 marriage in
    Boston; his move to and death in New York; then his
    descendants' migration line stretch west to Dallas and Austin.

🎞️ Export as GIF:
  • Export... → "Export Timeline as Animated GIF" saves the timeline
    animation (with your filters, heat map and paths) as a GIF to share
  • The GIF shows exactly what is visible: zoom and position the map
    first so every event you want is in view, then export

💾 Map Cache:
  • Map tiles are saved on this computer the first time they are shown,
    so the map redraws instantly, exports reuse them, and areas you have
    already viewed still work offline. The Cache button shows the size and
    can clear it

⚠ Places Not on the Map:
  • If a button appears at the bottom right, some events in this view
    have places with no map position. Click it to see which and why,
    then "Look Up Now" to locate them

▶ Play (animation):
  • Click "▶ Play" next to the timeline to watch the family's story
    unfold year by year: pins appear, each journey grows leg by
    leg across the map and (with the heat map on) hot spots build up
  • Click "⏸ Pause" or drag the slider to take over at any point;
    the whole run takes about 15 seconds

🔥 Heat Map:
  • Tick "🔥 Heat Map" to shade the map by how many events happened
    in each area: blue/green for a few, yellow/red for many
  • Follows your filters and the timeline, so it animates with Play
    and is included in PNG/PDF exports

📏 Measure Tool:
  • Click "📏 Measure", then click two points on the map
  • Shows the distance between them in km and miles
  • Click a third point to start a new measurement

📍 Jump to Event:
  • Click "📍 Jump to Event..." for a chronological list of every
    geocoded event for the current person - birth, death, every
    marriage, and every Life Event
  • Click any entry to recenter (and zoom in on) that location -
    handy when several events are close together or far apart and
    hard to spot at the current zoom level

🛣 Street View:
  • Click any marker, then "🛣 Street View" to open Google Street View
    for that spot in your web browser (shows current imagery)

💡 Tips:
  • Right-click any person → "View on Map"
  • Map uses OpenStreetMap tiles (free, no API key)`

	dialog.ShowInformation("Map View Help", helpText, mv.window)
}

// ShowMapWindow opens the map view in a new window.
func ShowMapWindow(s *store.Store, parentWindow fyne.Window, onNavigate func(personID int64)) {
	mapView := NewMapView(s, parentWindow, onNavigate)

	// Create new window with room for control panel
	mapWindow := fyne.CurrentApp().NewWindow("Map View - KrankyBear Genealogy")
	mapWindow.Resize(savedMapWindowSize())
	mapWindow.CenterOnScreen()

	// Set close button action
	if mapView.controlPanel != nil {
		// Find and update close button
		closeBtn := widget.NewButtonWithIcon("Close", theme.CancelIcon(), func() {
			mapWindow.Close()
		})
		closeBtn.Importance = widget.LowImportance

		// Rebuild control panel with proper close handler
		mapView.buildControlPanel()
	}

	mapWindow.SetOnClosed(func() {
		mapView.stopAnimation()
		saveMapWindowSize(mapWindow)
	})
	mapWindow.SetContent(mapView)
	mapWindow.Show()
}

// showMapViewDialog opens the map view centered on a specific person.
// This is the standard entry point from menus and context menus.
func showMapViewDialog(w fyne.Window, s *store.Store, personID int64, onNavigate func(int64)) {
	// Get the person
	person, err := s.GetPersonByID(personID)
	if err != nil {
		dialog.ShowError(fmt.Errorf("Cannot show map view: %w", err), w)
		return
	}

	// Create map window with room for control panel
	mapWindow := fyne.CurrentApp().NewWindow(fmt.Sprintf("Map View - %s", formatPersonName(*person)))
	mapWindow.Resize(savedMapWindowSize())
	mapWindow.CenterOnScreen()

	// Create map view widget
	var mapView *MapView
	mapView = NewMapView(s, mapWindow, func(pid int64) {
		onNavigate(pid)
		// Update map view to new person
		if newPerson, err := s.GetPersonByID(pid); err == nil {
			mapView.SetPersonFocus(newPerson)
			mapWindow.SetTitle(fmt.Sprintf("Map View - %s", formatPersonName(*newPerson)))
		}
	})

	// Set initial person BEFORE setting content (so UI builds with correct center)
	mapView.currentPerson = person
	
	// Try to center on person's birth location before building UI
	centered := false
	if person.BirthPlace != "" {
		// Check if already geocoded
		geocode, err := s.GetPlaceGeocode(person.BirthPlace)
		if err == nil && geocode != nil && geocode.GeocodeStatus == "success" {
			mapView.centerLat = geocode.Latitude
			mapView.centerLon = geocode.Longitude
			mapView.zoomLevel = 10
			centered = true
		} else {
			// Try to geocode it now (this will cache it for future use)
			// Note: This is synchronous and may take 1 second due to rate limiting
			geocode, err := s.GeocodePlace(store.CleanPlaceName(person.BirthPlace))
			if err == nil && geocode != nil {
				mapView.centerLat = geocode.Latitude
				mapView.centerLon = geocode.Longitude
				mapView.zoomLevel = 10
				centered = true
			}
		}
	}
	
	// Try death place if birth didn't work
	if !centered && person.DeathPlace != "" {
		geocode, err := s.GetPlaceGeocode(person.DeathPlace)
		if err == nil && geocode != nil && geocode.GeocodeStatus == "success" {
			mapView.centerLat = geocode.Latitude
			mapView.centerLon = geocode.Longitude
			mapView.zoomLevel = 10
			centered = true
		} else {
			// Try to geocode it now
			geocode, err := s.GeocodePlace(store.CleanPlaceName(person.DeathPlace))
			if err == nil && geocode != nil {
				mapView.centerLat = geocode.Latitude
				mapView.centerLon = geocode.Longitude
				mapView.zoomLevel = 10
				centered = true
			}
		}
	}
	
	// If still not centered, show a message
	if !centered {
		dialog.ShowInformation("No Location Data", 
			fmt.Sprintf("No geocoded location found for %s.\n\nPlease run Tools → Batch Geocoding first.", 
				formatPersonName(*person)), w)
	}
	
	mapWindow.SetOnClosed(func() {
		mapView.stopAnimation()
		saveMapWindowSize(mapWindow)
	})
	mapWindow.SetContent(mapView)
	mapWindow.Show()
}

// SetPersonFocus centers the map on a person's locations.
func (mv *MapView) SetPersonFocus(person *store.Person) {
	// Store the current person
	mv.currentPerson = person
	
	// Force reload of markers (clear cache to pick up any changes)
	mv.markers = nil
	
	// Try to center map on person's birth location
	centered := false
	if person.BirthPlace != "" {
		// Try to get geocoded location
		geocode, err := mv.store.GetPlaceGeocode(person.BirthPlace)
		if err == nil && geocode != nil && geocode.GeocodeStatus == "success" {
			// Center map on birth location
			mv.centerLat = geocode.Latitude
			mv.centerLon = geocode.Longitude
			mv.zoomLevel = 10 // City-level zoom
			centered = true
		}
	}
	
	// If no birth location, try death location
	if !centered && person.DeathPlace != "" {
		geocode, err := mv.store.GetPlaceGeocode(person.DeathPlace)
		if err == nil && geocode != nil && geocode.GeocodeStatus == "success" {
			mv.centerLat = geocode.Latitude
			mv.centerLon = geocode.Longitude
			mv.zoomLevel = 10
			centered = true
		}
	}
	
	// Update zoom label if it exists
	if mv.zoomLabel != nil {
		mv.zoomLabel.SetText(fmt.Sprintf("Zoom: %d", mv.zoomLevel))
	}
	
	// Update status label if UI is already built
	if mv.statusLabel != nil {
		if person.BirthPlace != "" {
			// Check geocode for debugging
			if geocode, err := mv.store.GetPlaceGeocode(person.BirthPlace); err == nil && geocode != nil {
				mv.statusLabel.SetText(fmt.Sprintf("Viewing: %s (Born: %s at %.4f, %.4f)", 
					formatPersonName(*person), person.BirthPlace, geocode.Latitude, geocode.Longitude))
			} else {
				mv.statusLabel.SetText(fmt.Sprintf("Viewing: %s (Born: %s - not geocoded)", 
					formatPersonName(*person), person.BirthPlace))
			}
		} else {
			mv.statusLabel.SetText(fmt.Sprintf("Viewing: %s", formatPersonName(*person)))
		}
	}
	
	// Refresh map to show new location
	if centered {
		mv.refreshMap()
	}
}

// drawMigrationPaths draws each person's journey: lines joining their birth,
// marriages, life events, moves and death (or current address) in date order,
// each with a small arrowhead showing the direction of travel. While the
// timeline is narrowed or playing, every leg grows between the years of the
// two events it joins, so the journey unfolds over time.
func (mv *MapView) drawMigrationPaths(markers []*MapMarker, minX, minY int, gridStartX, gridStartY float32, tileSize float32) []fyne.CanvasObject {
	vw, vh := mv.viewportSize()
	project := func(lat, lng float64) (float64, float64) {
		return mv.mapPixel(lat, lng, minX, minY, gridStartX, gridStartY)
	}

	var pathObjects []fyne.CanvasObject
	newLine := func(x0, y0, x1, y1 float64, col color.RGBA) {
		line := canvas.NewLine(col)
		line.StrokeWidth = 2
		line.Position1 = fyne.NewPos(float32(x0), float32(y0))
		line.Position2 = fyne.NewPos(float32(x1), float32(y1))
		pathObjects = append(pathObjects, line)
	}

	for _, leg := range buildPathLegsColoured(markers, mv.timelineYear, project, mv.branches.colourFn()) {
		cx0, cy0, cx1, cy1, ok := clipLine(leg.X0, leg.Y0, leg.X1, leg.Y1, float64(vw), float64(vh))
		if !ok {
			continue
		}
		newLine(cx0, cy0, cx1, cy1, leg.Col)

		// Arrowhead at the leading end, when that end is on screen.
		if leg.Arrow && cx1 == leg.X1 && cy1 == leg.Y1 {
			for _, wing := range arrowWings(leg) {
				newLine(leg.X1, leg.Y1, wing[0], wing[1], leg.Col)
			}
		}
	}

	return pathObjects
}

// mapClickCatcher wraps a canvas object to capture the exact tap position,
// unlike TappableContainer (context_menu.go) whose callback deliberately
// drops the *fyne.PointEvent for its simpler popup-menu use cases.
type mapClickCatcher struct {
	widget.BaseWidget
	content fyne.CanvasObject
	onTap   func(pos fyne.Position)
}

func newMapClickCatcher(content fyne.CanvasObject, onTap func(pos fyne.Position)) *mapClickCatcher {
	c := &mapClickCatcher{content: content, onTap: onTap}
	c.ExtendBaseWidget(c)
	return c
}

// CreateRenderer implements fyne.Widget.
func (c *mapClickCatcher) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.content)
}

// Tapped implements fyne.Tappable.
func (c *mapClickCatcher) Tapped(e *fyne.PointEvent) {
	if c.onTap != nil {
		c.onTap(e.Position)
	}
}

// screenToLatLng converts a position on the map canvas (in the same
// coordinate space as the most recent render) back to a lat/lng coordinate.
// It inverts the projection used to place tiles and markers
// (LatLngToTile + latLngToTilePixelOffset).
func (mv *MapView) screenToLatLng(pos fyne.Position) (float64, float64) {
	const tileSize = 256.0
	tileX := float64(pos.X-mv.lastGridStartX)/tileSize + float64(mv.lastGridMinX)
	tileY := float64(pos.Y-mv.lastGridStartY)/tileSize + float64(mv.lastGridMinY)
	ll := TileToLatLngF(tileX, tileY, mv.zoomLevel)
	return ll.Lat, ll.Lon
}

// handleMapClick processes a click on the map background for the measure
// tool. It's a no-op when the measure tool isn't active.
func (mv *MapView) handleMapClick(pos fyne.Position) {
	if !mv.measureMode {
		return
	}

	lat, lng := mv.screenToLatLng(pos)
	mv.registerMeasurePoint(lat, lng)
}

// registerMeasurePoint records a measure-tool click at an exact lat/lng.
// Used both for clicks on empty map area (via handleMapClick, which first
// inverts the screen position) and for clicks directly on a marker (which
// already knows its exact coordinates, more precise than hit-testing the
// background under the pin).
func (mv *MapView) registerMeasurePoint(lat, lng float64) {
	point := LatLng{Lat: lat, Lon: lng}

	if mv.measurePointA == nil || mv.measurePointB != nil {
		// Start a fresh measurement.
		mv.measurePointA = &point
		mv.measurePointB = nil
		mv.measureStatusLabel.SetText("Click a second point to measure distance...")
	} else {
		mv.measurePointB = &point
		dist := CalculateDistance(mv.measurePointA.Lat, mv.measurePointA.Lon, point.Lat, point.Lon)
		miles := dist * 0.621371
		mv.measureStatusLabel.SetText(fmt.Sprintf("📏 Distance: %.1f km (%.1f mi)", dist, miles))
	}

	mv.refreshMap()
}

// drawMeasureOverlay draws the measure tool's point markers and connecting
// line, using the same lat/lng-to-pixel projection as markers and paths.
func (mv *MapView) drawMeasureOverlay(minX, minY int, gridStartX, gridStartY float32) []fyne.CanvasObject {
	const tileSize = 256

	toScreen := func(p *LatLng) fyne.Position {
		tileCoord := LatLngToTile(p.Lat, p.Lon, mv.zoomLevel)
		pixelOffset := latLngToTilePixelOffset(p.Lat, p.Lon, mv.zoomLevel)
		x := gridStartX + float32((tileCoord.X-minX)*tileSize) + pixelOffset.X
		y := gridStartY + float32((tileCoord.Y-minY)*tileSize) + pixelOffset.Y
		return fyne.NewPos(x, y)
	}

	newPoint := func(pos fyne.Position) *canvas.Circle {
		const r = 5
		dot := canvas.NewCircle(color.RGBA{R: 255, G: 140, B: 0, A: 255})
		dot.StrokeColor = color.RGBA{R: 0, G: 0, B: 0, A: 255}
		dot.StrokeWidth = 1
		dot.Position1 = fyne.NewPos(pos.X-r, pos.Y-r)
		dot.Position2 = fyne.NewPos(pos.X+r, pos.Y+r)
		return dot
	}

	var objects []fyne.CanvasObject

	if mv.measurePointA != nil {
		posA := toScreen(mv.measurePointA)
		objects = append(objects, newPoint(posA))

		if mv.measurePointB != nil {
			posB := toScreen(mv.measurePointB)
			line := canvas.NewLine(color.RGBA{R: 255, G: 140, B: 0, A: 255})
			line.StrokeWidth = 2
			line.Position1 = posA
			line.Position2 = posB
			objects = append(objects, line, newPoint(posB))
		}
	}

	return objects
}

// calculateAgeAtEvent calculates a person's age at a specific event.
// Returns -1 if dates cannot be parsed.
func calculateAgeAtEvent(birthDate, eventDate string) int {
	birth := parseDateForSort(birthDate)
	event := parseDateForSort(eventDate)
	
	if birth.IsZero() || event.IsZero() {
		return -1
	}
	
	// Calculate age in years
	age := event.Year() - birth.Year()
	
	// Adjust if birthday hasn't occurred yet in event year
	if event.Month() < birth.Month() || (event.Month() == birth.Month() && event.Day() < birth.Day()) {
		age--
	}
	
	// Return -1 if age would be negative (event before birth)
	if age < 0 {
		return -1
	}
	
	return age
}

// showExportDialog displays the map export options dialog.
func (mv *MapView) showExportDialog() {
	// Create export options
	pngBtn := widget.NewButton("Export as PNG Image", func() {
		mv.exportMapAsPNG()
	})
	pngBtn.Importance = widget.HighImportance
	
	pdfBtn := widget.NewButton("Export as PDF Document", func() {
		mv.exportMapAsPDF()
	})
	pdfBtn.Importance = widget.HighImportance
	
	gifBtn := widget.NewButton("Export Timeline as Animated GIF", func() {
		mv.exportMapAsGIF()
	})
	gifBtn.Importance = widget.HighImportance

	// Info label
	infoLabel := widget.NewLabel("Export the current map view with all visible markers and paths, or the whole timeline as an animated GIF (follows the filters, heat map and paths shown).\n\nTip: the GIF shows exactly what is visible now, so zoom and position the map to include every event you want before exporting.")
	infoLabel.Wrapping = fyne.TextWrapWord
	
	// Dialog content
	content := container.NewVBox(
		widget.NewLabelWithStyle("Export Map", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
		infoLabel,
		widget.NewLabel(""),
		pngBtn,
		pdfBtn,
		gifBtn,
	)
	
	// Show dialog
	exportDialog := dialog.NewCustom("Export Map", "Cancel", content, mv.window)
	exportDialog.Resize(fyne.NewSize(420, 320))
	exportDialog.Show()
}

// exportMapAsPNG exports the current map view as a PNG image.
func (mv *MapView) exportMapAsPNG() {
	// Create file save dialog
	saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}

		runWithProgress(mv.window, "Exporting Map", "Downloading map tiles and rendering...\nThis may take 10-30 seconds.",
			func() error {
				// writer must stay open for the whole capture, then close -
				// closing it via an outer defer would race with (and likely
				// precede) this background write.
				defer writer.Close()
				return mv.captureMapToFile(writer)
			},
			func(err error) {
				if err != nil {
					dialog.ShowError(fmt.Errorf("Failed to export map: %v", err), mv.window)
					return
				}
				dialog.ShowInformation("Export Complete", "Map exported successfully as PNG!", mv.window)
			})
	}, mv.window)
	
	saveDialog.SetFileName("map_export.png")
	saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
	saveDialog.Show()
}

// exportMapAsPDF exports the current map view as a PDF document.
func (mv *MapView) exportMapAsPDF() {
	// Create file save dialog
	saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		defer writer.Close()
		
		// First, create a temporary PNG
		tmpFile, err := os.CreateTemp("", "map_export_*.png")
		if err != nil {
			dialog.ShowError(fmt.Errorf("Failed to create temporary file: %v", err), mv.window)
			return
		}
		defer os.Remove(tmpFile.Name())
		defer tmpFile.Close()
		
		// Capture map to temp PNG
		err = mv.captureMapToFile(tmpFile)
		if err != nil {
			dialog.ShowError(fmt.Errorf("Failed to capture map: %v", err), mv.window)
			return
		}
		tmpFile.Close()
		
		// Convert PNG to PDF
		err = mv.convertPNGtoPDF(tmpFile.Name(), writer)
		if err != nil {
			dialog.ShowError(fmt.Errorf("Failed to create PDF: %v", err), mv.window)
			return
		}
		
		dialog.ShowInformation("Export Complete", "Map exported successfully as PDF!", mv.window)
	}, mv.window)
	
	saveDialog.SetFileName("map_export.pdf")
	saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{".pdf"}))
	saveDialog.Show()
}

// captureMapToFile captures the current map view and writes it as PNG to the provided writer.
func (mv *MapView) captureMapToFile(writer interface{ Write([]byte) (int, error) }) error {
	// Use a reasonable fixed size for export (Full HD)
	width := 1920
	height := 1080
	
	// Create a new image
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	
	// Fill with light background color
	bgColor := color.RGBA{R: 240, G: 240, B: 240, A: 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)
	
	// Calculate tile grid for current view
	tileSize := 256
	centerTile := LatLngToTile(mv.centerLat, mv.centerLon, mv.zoomLevel)
	
	// Calculate how many tiles we need to cover the canvas
	numTilesX := (width / tileSize) + 2
	numTilesY := (height / tileSize) + 2
	
	// Calculate tile range
	minX := centerTile.X - numTilesX/2
	maxX := centerTile.X + numTilesX/2
	minY := centerTile.Y - numTilesY/2
	maxY := centerTile.Y + numTilesY/2
	
	// Download tiles in parallel for better performance
	type tileResult struct {
		x, y int
		img  image.Image
	}
	
	tileChan := make(chan tileResult, (maxX-minX+1)*(maxY-minY+1))
	var wg sync.WaitGroup
	
	// Limit concurrent downloads to avoid overwhelming the server
	semaphore := make(chan struct{}, 6)
	
	for tileX := minX; tileX <= maxX; tileX++ {
		for tileY := minY; tileY <= maxY; tileY++ {
			wg.Add(1)
			go func(x, y int) {
				defer wg.Done()
				
				// Acquire semaphore
				semaphore <- struct{}{}
				defer func() { <-semaphore }()
				
				// Download tile
				tileImg, err := mv.downloadRawTile(x, y, mv.zoomLevel)
				if err == nil && tileImg != nil {
					tileChan <- tileResult{x, y, tileImg}
				}
			}(tileX, tileY)
		}
	}
	
	// Close channel when all downloads complete
	go func() {
		wg.Wait()
		close(tileChan)
	}()
	
	// Composite downloaded tiles into main image
	for result := range tileChan {
		posX := (result.x - minX) * tileSize
		posY := (result.y - minY) * tileSize
		destRect := image.Rect(posX, posY, posX+tileSize, posY+tileSize)
		draw.Draw(img, destRect, result.img, image.Point{}, draw.Over)
	}
	
	// Heat map overlay (over the tiles, under paths and markers)
	if mv.showHeat {
		var pts []heatPoint
		for _, m := range mv.filterMarkers() {
			tc := LatLngToTile(m.Latitude, m.Longitude, mv.zoomLevel)
			off := latLngToTilePixelOffset(m.Latitude, m.Longitude, mv.zoomLevel)
			pts = append(pts, heatPoint{
				X: float64((tc.X-minX)*tileSize) + float64(off.X),
				Y: float64((tc.Y-minY)*tileSize) + float64(off.Y),
			})
		}
		draw.Draw(img, img.Bounds(), renderHeatmap(pts, width, height, heatRadiusFor(width)), image.Point{}, draw.Over)
	}

	// Draw migration paths (underneath markers)
	if mv.showPaths && len(mv.markers) > 0 {
		mv.drawExportPaths(img, minX, minY, tileSize)
	}
	
	// Draw markers on top
	mv.drawExportMarkers(img, minX, minY, tileSize)
	drawBranchLegend(img, mv.branches.Legend())
	
	// Encode as PNG
	return png.Encode(writer, img)
}

// downloadRawTile returns a map tile as an image, from the disk cache when it has
// one and otherwise by downloading (and saving) it.
func (mv *MapView) downloadRawTile(x, y, zoom int) (image.Image, error) {
	data, err := sharedTileStore().Get(x, y, zoom)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// drawExportPaths draws migration paths on the export image.
func (mv *MapView) drawExportPaths(img *image.RGBA, minX, minY, tileSize int) {
	for _, person := range groupByPerson(mv.markers) {
		path := chronologicalPath(person)
		lineColor := color.RGBA{R: 100, G: 100, B: 255, A: 255} // Blue for deceased
		for _, m := range path {
			if m.Type == MarkerCurrentAddress {
				lineColor = color.RGBA{R: 50, G: 200, B: 50, A: 255} // Green for living
			}
		}
		if len(path) > 0 && mv.branches.Active() {
			lineColor = mv.branches.ColourFor(path[0].PersonID)
		}
		for i := 0; i+1 < len(path); i++ {
			a, b := path[i], path[i+1]
			aTile := LatLngToTile(a.Latitude, a.Longitude, mv.zoomLevel)
			aOff := latLngToTilePixelOffset(a.Latitude, a.Longitude, mv.zoomLevel)
			bTile := LatLngToTile(b.Latitude, b.Longitude, mv.zoomLevel)
			bOff := latLngToTilePixelOffset(b.Latitude, b.Longitude, mv.zoomLevel)
			drawMapLine(img,
				(aTile.X-minX)*tileSize+int(aOff.X), (aTile.Y-minY)*tileSize+int(aOff.Y),
				(bTile.X-minX)*tileSize+int(bOff.X), (bTile.Y-minY)*tileSize+int(bOff.Y),
				lineColor)
		}
	}
}

// drawExportMarkers draws markers on the export image.
func (mv *MapView) drawExportMarkers(img *image.RGBA, minX, minY, tileSize int) {
	for _, marker := range mv.markers {
		// Filter markers based on visibility settings
		if (marker.Type == MarkerBirth && !mv.showBirths) ||
			(marker.Type == MarkerDeath && !mv.showDeaths) ||
			(marker.Type == MarkerMarriage && !mv.showMarriages) ||
			(marker.Type == MarkerCurrentAddress && !mv.showBirths) {
			continue
		}
		
		// Calculate marker position
		markerTile := LatLngToTile(marker.Latitude, marker.Longitude, mv.zoomLevel)
		markerOffset := latLngToTilePixelOffset(marker.Latitude, marker.Longitude, mv.zoomLevel)
		markerX := (markerTile.X-minX)*tileSize + int(markerOffset.X)
		markerY := (markerTile.Y-minY)*tileSize + int(markerOffset.Y)
		
		// Draw marker
		markerRadius := 8
		markerColor := getMapMarkerColor(marker.Type)
		if mv.branches.Active() {
			markerColor = mv.branches.ColourFor(marker.PersonID)
		}
		drawMapFilledCircle(img, markerX, markerY, markerRadius, markerColor)
		
		// Draw border
		borderColor := color.RGBA{R: 0, G: 0, B: 0, A: 255}
		drawMapCircle(img, markerX, markerY, markerRadius, borderColor)
	}
}

// drawMapLine draws a line between two points using Bresenham's algorithm.
func drawMapLine(img *image.RGBA, x0, y0, x1, y1 int, col color.Color) {
	dx := absInt(x1 - x0)
	dy := absInt(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	
	for {
		if x0 >= 0 && x0 < img.Bounds().Dx() && y0 >= 0 && y0 < img.Bounds().Dy() {
			img.Set(x0, y0, col)
			// Draw thicker line (2px wide)
			if x0+1 < img.Bounds().Dx() {
				img.Set(x0+1, y0, col)
			}
			if y0+1 < img.Bounds().Dy() {
				img.Set(x0, y0+1, col)
			}
		}
		
		if x0 == x1 && y0 == y1 {
			break
		}
		
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// drawMapFilledCircle draws a filled circle at the given position.
func drawMapFilledCircle(img *image.RGBA, cx, cy, radius int, col color.Color) {
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= radius*radius {
				px, py := cx+x, cy+y
				if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
					img.Set(px, py, col)
				}
			}
		}
	}
}

// drawMapCircle draws a circle outline at the given position.
func drawMapCircle(img *image.RGBA, cx, cy, radius int, col color.Color) {
	x, y, d := radius, 0, 1-radius
	for x >= y {
		points := []struct{ x, y int }{
			{cx + x, cy + y}, {cx + y, cy + x},
			{cx - x, cy + y}, {cx - y, cy + x},
			{cx + x, cy - y}, {cx + y, cy - x},
			{cx - x, cy - y}, {cx - y, cy - x},
		}
		for _, p := range points {
			if p.x >= 0 && p.x < img.Bounds().Dx() && p.y >= 0 && p.y < img.Bounds().Dy() {
				img.Set(p.x, p.y, col)
			}
		}
		y++
		if d <= 0 {
			d += 2*y + 1
		} else {
			x--
			d += 2*(y-x) + 1
		}
	}
}

// absInt returns the absolute value of an integer.
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// getMapMarkerColor returns the color for a given marker type.
func getMapMarkerColor(markerType MarkerType) color.Color {
	switch markerType {
	case MarkerBirth:
		return color.RGBA{R: 50, G: 200, B: 50, A: 255} // Green
	case MarkerDeath:
		return color.RGBA{R: 50, G: 50, B: 50, A: 255} // Dark gray
	case MarkerMarriage:
		return color.RGBA{R: 255, G: 150, B: 200, A: 255} // Pink
	case MarkerCurrentAddress:
		return color.RGBA{R: 100, G: 255, B: 100, A: 255} // Light green
	case MarkerEvent:
		return color.RGBA{R: 150, G: 80, B: 220, A: 255} // Purple
	default:
		return color.RGBA{R: 128, G: 128, B: 128, A: 255} // Gray
	}
}


// convertPNGtoPDF converts a PNG file to PDF.
func (mv *MapView) convertPNGtoPDF(pngPath string, writer interface{ Write([]byte) (int, error) }) error {
	// Create PDF
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.AddPage()
	
	// Get page dimensions
	pageWidth, pageHeight := pdf.GetPageSize()
	marginX, marginY := 10.0, 10.0
	maxWidth := pageWidth - 2*marginX
	maxHeight := pageHeight - 2*marginY
	
	// Add title
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(pageWidth-2*marginX, 10, "Geographic Map Export", "", 1, "C", false, 0, "")
	pdf.Ln(5)
	
	// Add map image
	imageOptions := gofpdf.ImageOptions{
		ImageType: "PNG",
		ReadDpi:   true,
	}
	
	// Calculate scaled dimensions to fit page
	pdf.ImageOptions(pngPath, marginX, marginY+15, maxWidth, maxHeight-15, false, imageOptions, 0, "")
	
	// Add footer with map details
	pdf.SetY(pageHeight - 15)
	pdf.SetFont("Arial", "I", 10)
	viewModeText := fmt.Sprintf("View: %s", mv.viewMode)
	if mv.currentPerson != nil && mv.viewMode == "person" {
		viewModeText = fmt.Sprintf("Person: %s %s", mv.currentPerson.GivenName, mv.currentPerson.Surname)
	}
	pdf.CellFormat(pageWidth-2*marginX, 5, viewModeText, "", 1, "L", false, 0, "")
	
	markerInfo := fmt.Sprintf("Markers: %d total", len(mv.markers))
	if mv.markerStatsLabel != nil && mv.markerStatsLabel.Text != "" {
		markerInfo = mv.markerStatsLabel.Text
	}
	pdf.CellFormat(pageWidth-2*marginX, 5, markerInfo, "", 1, "L", false, 0, "")
	
	// Write PDF to output
	return pdf.Output(writer)
}

// viewportSize returns the size of the map area in pixels, falling back to a
// sensible default until the window has been laid out.
func (mv *MapView) viewportSize() (int, int) {
	if mv.viewW > 0 && mv.viewH > 0 {
		return mv.viewW, mv.viewH
	}
	return 900, 600
}

// viewSizeChanged records a new map area size and, after the user stops
// resizing, redraws the map so it fills the space.
func (mv *MapView) viewSizeChanged(size fyne.Size) {
	w, h := int(size.Width), int(size.Height)
	if w <= 0 || h <= 0 || (w == mv.viewW && h == mv.viewH) {
		return
	}
	mv.viewW, mv.viewH = w, h
	if mv.resizeTimer != nil {
		mv.resizeTimer.Stop()
	}
	// The timer fires on its own goroutine, and refreshMap touches widgets.
	mv.resizeTimer = time.AfterFunc(150*time.Millisecond, func() { fyne.Do(mv.refreshMap) })
}

// mapAreaLayout gives the map every bit of space the window offers and tells
// the MapView how big that is.
type mapAreaLayout struct{ mv *MapView }

func (l *mapAreaLayout) MinSize(_ []fyne.CanvasObject) fyne.Size { return fyne.NewSize(400, 300) }

func (l *mapAreaLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
	l.mv.viewSizeChanged(size)
}

const (
	mapWindowWidthPref  = "mapWindowWidth"
	mapWindowHeightPref = "mapWindowHeight"
)

// savedMapWindowSize returns the size the map window had when it was last
// closed, or a laptop-friendly default the first time.
func savedMapWindowSize() fyne.Size {
	prefs := fyne.CurrentApp().Preferences()
	w := float32(prefs.IntWithFallback(mapWindowWidthPref, 950))
	h := float32(prefs.IntWithFallback(mapWindowHeightPref, 800))
	if w < 500 || h < 400 {
		return fyne.NewSize(950, 800)
	}
	return fyne.NewSize(w, h)
}

// saveMapWindowSize remembers the map window's size for next time.
func saveMapWindowSize(win fyne.Window) {
	size := win.Canvas().Size()
	if size.Width < 500 || size.Height < 400 {
		return
	}
	prefs := fyne.CurrentApp().Preferences()
	prefs.SetInt(mapWindowWidthPref, int(size.Width))
	prefs.SetInt(mapWindowHeightPref, int(size.Height))
}

// showTileCacheDialog shows how much map data is saved on this computer and lets
// the user clear it.
func (mv *MapView) showTileCacheDialog() {
	tiles := sharedTileStore()

	status := widget.NewLabelWithStyle("Counting saved tiles...", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	where := widget.NewLabel("Saved in:\n" + tiles.dir)
	where.Wrapping = fyne.TextWrapBreak
	info := widget.NewLabel("Map tiles are saved the first time they are shown, so the map redraws instantly, " +
		"exports reuse them, and areas you have already viewed still work without an internet connection.\n\n" +
		fmt.Sprintf("Saved tiles are re-checked after %d days. The cache is kept under %s by removing the oldest tiles. "+
			"It is safe to clear: tiles are simply downloaded again when needed.",
			int(tileMaxAge.Hours()/24), formatBytes(tileMaxBytes)))
	info.Wrapping = fyne.TextWrapWord

	refresh := func() {
		go func() {
			n, size := tiles.Stats()
			fyne.Do(func() {
				status.SetText(fmt.Sprintf("%d tiles saved, using %s", n, formatBytes(size)))
			})
		}()
	}
	clearBtn := widget.NewButton("Clear Saved Tiles", func() {
		dialog.ShowConfirm("Clear Map Cache", "Delete all saved map tiles?\n\nThey will be downloaded again as needed.", func(ok bool) {
			if !ok {
				return
			}
			if err := tiles.Clear(); err != nil {
				dialog.ShowError(fmt.Errorf("could not clear the map cache: %w", err), mv.window)
				return
			}
			mv.tileDownloader.ClearCache()
			refresh()
		}, mv.window)
	})

	d := dialog.NewCustom("Map Cache", "Close", container.NewVBox(status, where, widget.NewSeparator(), info, clearBtn), mv.window)
	d.Resize(fyne.NewSize(480, d.MinSize().Height))
	d.Show()
	refresh()
}
