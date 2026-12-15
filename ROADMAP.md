# KrankyBear Genealogy - Feature Roadmap

## Vision
Build a modern, fast, cross-platform genealogy application that combines the best of PAF with contemporary UX, while remaining simpler and more intuitive than Gramps, GenoPro, and other legacy tools.

---

## ✅ Completed Features (v1.0)
- Cross-platform support (Mac, Windows, Linux)
- SQLite database storage
- GEDCOM import/export (with branch-specific export)
- GenoPro (.gno) import
- Gramps (.db) import (Phase 1 & 2: core data, notes, media references)
- Three-view interface (Family, Pedigree, Individual)
- Context switching between views
- Smart relationship linking (auto-link children to both parents)
- Multiple marriage support with PAF-style display
  - Smart prioritization: defaults to current/most recent marriage
  - Improved button layout: two-row design for better width management
- Marriage/relationship editing (dates, places, types, end reasons)
- Contact information fields (address, email, phone)
- **Media management (photos, documents) with blob storage**
- **Thumbnail generation for fast loading**
- **Media viewer/gallery per person**
- **Keyboard shortcuts** (23 shortcuts for common actions)
- **Statistics Dashboard** (comprehensive database statistics)
- Data Quality Report (interactive)
- Living Status Report (age-based inconsistency detection)
- Focus User preference with search
- System tray and menu bar integration
- Theme support (Light/Dark/System)
- Update checker integration
- Relationship calculator (shows relationship to focus user)
- **Independent Relationship Calculator** (calculate relationships between any two people)
- Database backup/restore (timestamped ZIP files)
- Alphabetical sorting with incomplete records at end
- Delete person with relationship cleanup
- Hot database switching (no restart required)

---

## ✅ Phase 2: Data Import & Migration (Completed)

### Gramps Import ⭐ HIGH PRIORITY
**Phase 1: Core Data (✓ Complete)**
- ✅ Import people (name, gender)
- ✅ Parse JSON to extract birth/death dates and places
- ✅ Import family relationships (spouse, parent-child)
- ✅ Map Gramps handles to internal IDs
- ✅ Deduplication based on name+birthdate

**Phase 2: Enhanced Data (✓ Complete)**
- ✅ Import notes to Person.Notes field
- ✅ Import UIDs for cross-reference
- ✅ Import media references (paths and descriptions) to notes


### Other Import Formats (🚫 Won't Do)
- 🚫 Most applications (Family Tree Maker, Ancestry.com, MyHeritage, etc.) export to GEDCOM
- ✅ Our robust GEDCOM import handles these already
- ✅ Only implemented GenoPro and Gramps because they have unique benefits:
  - ✅ GenoPro: Proprietary XML format users may not know how to export
  - ✅ Gramps: SQLite database preserves more structure and notes

---

## ✅ Phase 3: Media & Documents (Complete)

### Core Media Features ⭐ HIGH PRIORITY (✓ Complete)
**Default: Blob Storage in Database**
- ✅ Store images as BLOBs in database (single-file portability)
- ✅ Generate and store thumbnails for fast UI loading
- ✅ Store full-resolution images for viewing/editing
- ✅ Lazy-load full-res only when needed
- ✅ Supported image formats: JPEG, PNG, GIF, WebP

**Optional: External Media Links**
- ✅ Allow linking to external files for power users
- ✅ Clear UI indication when media is "external" (🔗 icon for working links)
- ✅ OS default viewer for external files
- ✅ Warning system for broken external links (⚠️ icon + "BROKEN LINK" message)

**Many-to-Many Media Linking** (✓ Complete)
- ✅ Link single media to multiple people (family photos, wedding photos)
- ✅ "Unlink" vs "Delete" logic (unlink removes link, delete only when last link)
- ✅ Show link count and linked people in media views
- ✅ Manage links dialog (add/remove people from media)

**Implementation Completed:**
1. ✅ `media` table with many-to-many `person_media` junction table
2. ✅ Media management UI (attach, view, edit, delete, manage links)
3. ✅ Person Edit dialog with "Manage Photos & Media" button
4. ✅ Media viewer/gallery for each person
5. ✅ **Media Library** - centralized view of all media
6. ✅ Global "Add Media" with multi-person selection
7. ✅ Auto-refresh after adding media
8. ✅ Include media in backup/export operations, separate zip

### Document & Video Support (✓ Complete)
- ✅ PDF support (birth certificates, documents)
- ✅ Video support (MP4, MOV)
- ✅ Office documents (Word, Excel, PowerPoint - .doc, .docx, .xls, .xlsx, .ppt, .pptx)
- ✅ Placeholder thumbnails for non-image media (color-coded: red=documents, blue=videos)
- ✅ Open in OS default application (Preview, Office, video player, etc.)
- ✅ Temporary file creation for database-stored non-images


---

## 📊 Phase 4: Reports & Analysis

### Reports ⭐ MEDIUM PRIORITY
- ✅ **Statistics Dashboard**: Comprehensive database overview
  - ✅ Total people count, living vs. deceased ratio
  - ✅ Relationship and marriage counts
  - ✅ Relationship calculator between any two people records, linked or not
  - ✅ Data quality percentages (complete vs. incomplete)
  - ✅ Media file counts
  - ✅ Top 10 most common surnames with counts
  - ✅ Timeline span and estimated generations
- ✅ **Duplicate Detection & Merge**: Find potential duplicates based on name/date similarity with intelligent merge functionality
- ✅ **Conflicts Report**: Impossible dates (married before birth, died before birth, parent too young/old, child born after parent death, etc.)
- ✅ **Timeline View**: Visual chronological display of all life events (births, deaths, marriages) with year grouping and event icons
- ✅ **Descendant Report**: All descendants of selected person with generation counts and interactive navigation
- ✅ **Ancestor Report**: All ancestors of selected person in ahnentafel numbering format with pedigree collapse detection
- ✅ **Family Group Sheet**: Traditional nuclear family report showing parents, marriage details, and all children with spouses; alternatively shows parental family with siblings for unmarried individuals
- ✅ **Missing Information Report**: List people with missing birth/death/marriage data (Data Quality Report)
- ✅ **Age & Lifespan Statistics**: Oldest living person, oldest deceased person, and average lifespan calculations in Statistics Dashboard
- ✅ **Geographic Distribution Report**: Birth and death locations grouped by place with counts, interactive navigation to people born/died in each location


### Interactive Reports
- ✅ Click any person in any in-application report to navigate to them in the main dialog
**Note:** Phase 4 is functionally complete. The following features are moved to Phase 11 (see below).

---

## Phase 5: Gramps Import Advanced Features (Future)
- ✅ We have equivalent features, but not currently Gramps import
- 🚫 Import source citations from Gramps
- 🚫 Import full event system data from Gramps
- 🚫 Import research logs from Gramps

### Advanced Media Features (Future)
- 🚫 Face tagging (link faces in photos to people)
- ✅ Photo timeline view (v1.8.0: browse by year, filter by person, thumbnails load on demand)
- ✅ Automatic photo organization by date/person (v1.8.0: Photo Timeline groups by EXIF date and filters by person)
- ✅ Batch photo import with metadata parsing (v1.8.0: folder import, EXIF dates, duplicate skipping)
- ⏳ Video thumbnails from first frame

### Document & Video Support (Not Completed Parts)
- 🚫 Document scanning integration (Future)
- 🚫 OCR for searchable documents (Future)

---

## 🔍 Phase 6: Research Tools

### Research Management
- ✅ **Recent People & Bookmarks**: Track recently accessed people (up to 20) and bookmark/star important people for quick access
  - ✅ Automatic tracking of person access with timestamps
  - ✅ Bookmark toggle button in toolbar (⭐ Bookmark / ★ Bookmarked)
  - ✅ Recent People report showing last 20 accessed people with timestamps
  - ✅ Bookmarked People report for quick access to starred individuals
  - ✅ Keyboard shortcut (Cmd/Ctrl+W) for toggling bookmarks
  - ✅ Visual indicators (★) throughout the application:
    - ✅ Main people list (left panel)
    - ✅ Family View (all people displayed)
    - ✅ Pedigree View (all ancestors)
    - ✅ Individual View (table listing)
    - ✅ All reports and dialogs
- ✅ **Research To-Do List**: Per-person research task tracking
  - ✅ Create, edit, delete todo items for each person
  - ✅ Priority levels (low/medium/high) with color coding (🟢🟡🔴)
  - ✅ Mark tasks as completed/pending with timestamps
  - ✅ Additional notes field for each todo
  - ✅ "All Pending To-Dos" report grouped by priority
  - ✅ Visual indicators (📝) for people with pending tasks:
    - ✅ Main people list (left panel)
    - ✅ Family View (all people)
    - ✅ Pedigree View (all ancestors)
    - ✅ Individual View (table)
  - ✅ Access via person edit dialog ("📝 Manage Research To-Do" button)
  - ✅ One-click navigation from todo reports to person records
- ✅ **Source Citations**: Link records to sources/documents
  - ✅ Sources Library for managing all sources
  - ✅ Source types: vital records, census, church records, books, websites, other
  - ✅ Comprehensive source fields: author, publication, repository, call number/URL, notes
  - ✅ Citation manager per person - link sources with specific details
  - ✅ Citation fields: page/line/entry details, transcription, confidence level (low/medium/high), notes
  - ✅ Visual indicators (📚) for people with sources
  - ✅ "People Without Sources" report - identify documentation gaps
  - ✅ View all citations for a source
  - ✅ Access via Family View ("📚 Manage Sources" button)
  - ✅ Integration throughout all views
- ✅ **Research Log**: Track research activities and sources checked
  - ✅ Record what you searched, where, and what you found
  - ✅ Search date, repository/location, record type
  - ✅ Search goal and results tracking
  - ✅ Optional linking to specific people
  - ✅ Research Log manager (Media → Research Log)
  - ✅ Per-person research log view
  - ✅ "Recent Research Activity" report
  - ✅ Access via Family View ("🔍 Research Log" button)
  - ✅ Never duplicate your research efforts
- ✅ **Research Notes and Tools**: Project-wide research tracking
  - ✅ **Project Notes / Scratchpad** (v1.5.1): Database-backed notes for overall project
  - ✅ **People with Research Logs Report** (v1.5.1): See all people with research documentation
  - ✅ Complete research workflow (to-dos, logs, reports, project notes)
- **✅ Date Calculator**: Calculate time spans between dates (similar to PAF)
  - ✅ Start date and end date (calendar picker or manual entry)
  - ✅ Display years, months, and days elapsed
  - ✅ Useful for: calculating ages at events, time between births/deaths, validating timelines
  - ✅ Access via Tools menu
- **✅ Mapping**: Map capability to use APIs and draw a map with markers indicating people locations
- ✅ **Independent Relationship Calculator** (✓ Completed in v1.1 - calculate relationships between any two people with common ancestor detection) 

### Data Quality Tools
- ✅ **Standardization Helper** (v1.3.0): Global Search & Replace for place names
  - ✅ Find and replace across all place fields
  - ✅ Case-sensitive/insensitive search
  - ✅ Preview before applying changes
  - ✅ Batch standardization (e.g., "USA" → "United States")
- ✅ **Name Standardization** (v1.3.0): Name Case Conversion tool
  - ✅ Smart proper case conversion
  - ✅ Handles McDonald, O'Brien, van der Berg patterns
  - ✅ Roman numerals and suffixes (Jr., Sr., Esq.)
  - ✅ Preview before applying
- ✅ **Relationship Validator** (v1.2.0): Conflicts Report
  - ✅ Detects impossible dates (death before birth)
  - ✅ Identifies impossible relationships (parent born after child)
  - ✅ Review/validation system
  - ✅ Mark conflicts as reviewed to hide from reports
- ✅ **Duplicate Detection** (v1.2.0): Intelligent matching with merge capability
  - ✅ Name similarity matching
  - ✅ Birth date comparison
  - ✅ Smart scoring algorithm
  - ✅ Manual merge capability
  - ✅ Review system to mark false positives
- **✅ Date Format Validator**: Smart date parsing and validation (v1.5.3)
  - ✅ Real-time validation with visual feedback
  - ✅ Calendar picker integration
  - ✅ Support for genealogy date formats (abt, bef, aft)
  - ✅ Multiple format support (YYYY-MM-DD, DD Mon YYYY, etc.)
- **✅ Name Variations**: Track alternate spellings/names (v1.5.3)
  - ✅ Database table for alternate names
  - ✅ Management UI in person editor
  - ✅ Search integration
  - ✅ Display in person views
  - ✅ Support for nicknames, maiden names, spellings, etc.

---

## 🤝 Phase 7: Collaboration & Sharing

### Sharing Features
- **✅ Selective Branch Export**: Already implemented
- **✅ Change Tracking**: Persistent audit log of all edits (who, when, what) - Completed in v1.7.0
- **⏳ GEDCOM Merge**: Import another GEDCOM and resolve conflicts
  - ⏳ Side-by-side comparison
  - ⏳ Manual conflict resolution
  - ⏳ Smart duplicate detection
- **🚫 Collaborative Editing**: Lock mechanism for multi-user scenarios - low priority, most use is expected to be single user
- ✅ **Family Website Generator** (v1.4.0): Complete multi-page static HTML website from database
  - ✅ Individual person pages with photos and relationships
  - ✅ Places index page (geographic organization)
  - ✅ Timeline page (chronological events)
  - ✅ Statistics dashboard with charts
  - ✅ Sources page (organized by type)
  - ✅ JavaScript search (real-time client-side)
  - ✅ Privacy controls (hide/limit living people)
  - ✅ Photo & media embedding (Base64)
  - ✅ Responsive design with modern CSS

### Privacy & Security
- ✅ **Privacy Flags** (v1.0+): Person.IsLiving field marks people as living
  - ✅ Used throughout application for privacy-sensitive operations
  - ✅ Manual toggle per person in edit dialog
  - ✅ Living Status Report to identify inconsistencies
- ✅ **Living People Protection** (v1.2+): Bulk mark people as living
  - ✅ "Mass Mark Living" tool (Reports → Actions)
  - ✅ Identify people likely living based on birth dates
  - ✅ Bulk update living status with age-based detection
- ✅ **Selective Export** (v1.4.0+): Export with comprehensive privacy controls
  - ✅ Privacy dialog for HTML/PDF exports
  - ✅ Two privacy modes: "Hide all living" or "Show limited info for living"
  - ✅ Birth dates/places withheld for living people
  - ✅ Marriage details hidden for living couples
  - ✅ Privacy notes displayed throughout exports
  - ✅ GDPR and privacy law compliance
- **✅ Password Protection**: Optional database encryption (SQLCipher) - released in v1.9.0, production ready

---

## 💡 Phase 8: Modern UX Enhancements

### User Experience
- ✅ **Keyboard Shortcuts**: Quick navigation and common actions (16 shortcuts implemented)
  - ✅ Ctrl/Cmd+F: Focus search/filter
  - ✅ Ctrl/Cmd+N: New person
  - ✅ Ctrl/Cmd+E: Edit current person
  - ✅ Ctrl/Cmd+G: Go to Focus User
  - ✅ Ctrl/Cmd+1/2/3: Switch views
  - ✅ Ctrl/Cmd+T: Statistics Dashboard
  - ✅ Ctrl/Cmd+R: Data Quality Report
  - ✅ Ctrl/Cmd+D: Delete person
  - ✅ Ctrl/Cmd+O: Open database
  - ✅ Ctrl/Cmd+P / Ctrl/Cmd+,: Settings
  - ✅ Ctrl/Cmd+Q: Quit application
  - ✅ **Keyboard Shortcuts Preferences**: Full customization with conflict detection and reset to defaults
- ✅ **Recent People**: Quick access to recently viewed records (Completed in v1.2)
- ✅ **Bookmarks/Favorites**: Star important people for quick access (Completed in v1.2)
- ✅ **Advanced Search**: Multi-field search with filters (Completed in v1.3)
  - ✅ Name, date range, place, gender criteria
  - ✅ Boolean filters (living, deceased, has media, sources, todos, bookmarked)
  - ✅ Export results to CSV, JSON, XML
  - ✅ Keyboard shortcut: Cmd/Ctrl+Shift+F
- ✅ **Quick Actions / Context Menus** (Completed in v1.3): Right-click menus for common actions
  - ✅ Available on all person boxes in every view
  - ✅ Navigation shortcuts (Set Focus, View in Fan/Descendant Chart)
  - ✅ Quick actions (Bookmark, To-Dos, Sources, Research Log)
  - ✅ Copy information (Name, ID)
  - ✅ Generate reports (Ancestor, Descendant)
- ✅ **Global Search and Replace** (Completed in v1.3): Find and replace text across all records
  - ✅ Search for specific place names, dates, or text in notes
  - ✅ Replace all occurrences (e.g., "New York" → "New York, USA")
  - ✅ Search in Birth/Death Place, Address, City, State, Country, Notes, or All Place Fields
  - ✅ Case-sensitive option
  - ✅ Preview all matches before applying changes
  - ✅ Useful for standardizing place names, correcting spelling errors
- ✅ **Global Name Case Conversion** (Completed in v1.3): Fix inconsistent capitalization in names
  - ✅ Convert names to Proper Case, UPPERCASE, or lowercase
  - ✅ Handle special cases:
    - ✅ Name prefixes: McDonald, O'Brien, van der Berg
    - ✅ Roman numerals: I, II, III, IV, V (stay uppercase)
    - ✅ Suffixes: Jr., Sr., Esq., PhD, MD (proper format)
  - ✅ Apply to Given Names, Surnames, Both, or Preferred Names
  - ✅ Preview all affected records before applying
  - ✅ Useful after importing data with uppercase-only names
- ✅ **Undo/Redo** (v1.5.2): Revert recent changes (edit person, delete, add relationships)
  - ✅ Core system fully integrated into all edit operations
  - ✅ Edit Menu with Undo/Redo items
  - ✅ Keyboard shortcuts (Cmd/Ctrl+Z for Undo, Cmd/Ctrl+Shift+Z for Redo)
  - ✅ 50-operation history buffer
  - ✅ Support for person edits, deletions, and relationship changes
  - ✅ Automatic UI state updates
  - ✅ Thread-safe implementation

### Visualization
- ✅ **Enhanced Pedigree View** (Completed in v1.3):
  - ✅ Expand to 4-8 generations dynamically
  - ✅ Zoom controls (50-200%)
  - ✅ Color coding (by gender, living status, data completeness)
  - ✅ Collapsible branches
  - ✅ Context menus
- ✅ **Fan Chart** (Completed in v1.3): Circular ancestor view
  - ✅ Concentric rings for each generation (3-6 generations)
  - ✅ Gender-based color coding (pink/blue)
  - ✅ Enhanced Mode (show spouses & children)
  - ✅ Interactive navigation (click boxes)
  - ✅ Dynamic bidirectional synchronization
  - ✅ Context menus
  - ✅ Legend and help system
  - ✅ Laptop-friendly compact layout
- ✅ **Descendant Chart** (Completed in v1.3): Visual tree of descendants
  - ✅ Dynamic generations (3-8)
  - ✅ Color coding (by gender, living status, data completeness)
  - ✅ Zoom controls (50-200%)
  - ✅ Enhanced Mode (show spouses grouped with children)
  - ✅ Collapsible branches
  - ✅ Dynamic bidirectional synchronization
  - ✅ Context menus
- ✅ **Timeline View**: Horizontal timeline of person's life events (Completed in v1.4.0)
- ✅ **Map View** (v1.5.0 & v1.5.1): Geographic visualization of life events - COMPLETE
  - ✅ OpenStreetMap integration with interactive markers
  - ✅ Multi-person views (Person, All People, Descendants, Ancestors)
  - ✅ Advanced filtering (surname, date range, living status)
  - ✅ Generation-based color coding
  - ✅ Geocoding system with database caching
  - ✅ Geographic statistics and analysis reports
  - ✅ Migration distance calculations
  - ✅ 18 zoom levels with auto-centering
  - ✅ Marker statistics display
  - ✅ Timeline slider - Completed in v1.7.0
  - ✅ Heat map overlay and animated timeline - v1.9.1
  - ⏳ Historical overlays (deferred)

### Data Entry Helpers
- **✅ Smart Date Entry**: Parse "May 1945", "1945", "abt 1945", etc. (v1.5.3)
  - ✅ Real-time date validation
  - ✅ Calendar picker integration
  - ✅ Support for genealogy date qualifiers (abt, bef, aft, circa)
  - ✅ Multiple format parsing (YYYY-MM-DD, DD Mon YYYY, Mon YYYY, YYYY, M/D/YYYY)
- **✅ Place Autocomplete**: Suggest standard place names as you type (v1.6)
  - ✅ Inline dropdown for place name entry
  - ✅ Search existing places in database
  - ✅ Real-time suggestions as user types
  - ✅ Apply to all place fields
- **✅ Name Authority**: Suggest standard name formats (v1.6.0)
  - ✅ Given name autocomplete with frequency counts
  - ✅ Surname autocomplete with frequency counts
  - ✅ Apply to all name entry fields (Person Edit, Advanced Search, Alternate Names)
  - ✅ Shows usage count for common names (e.g., "John (15)")
  - ✅ Improves data consistency and reduces typos
- **🚫 Relationship Suggestions**: AI-assisted relationship detection from notes (future)

---

## 🔧 Phase 9: Advanced Features

### Performance & Scalability
- ✅ **Indexed Search**: Full-text search across all fields (✓ Completed in v1.6.0)
- ✅ **Large Database Optimization**: Batch person indicators replacing per-row queries in the People list and Individual View (✓ Completed in v1.7.0)
- ✅ **Background Processing**: Import/export/backup/restore in background threads (✓ Completed in v1.7.0)
- **⏳ Lazy Loading**: Load views progressively for large datasets (not yet needed - profiling in v1.7.0 showed the bottleneck was per-row queries, not the underlying data load; revisit if databases grow well past 10,000 people)

### Integration (Future)
- **✅ Online Search Integration**: Quick links to Ancestry, FamilySearch, etc. - Completed in v1.7.0
- **🚫 Census Data Import**: Import from online census records
- **🚫 DNA Integration**: Link to DNA test results (23andMe, Ancestry DNA)
- **✅ Calendar Integration**: Export birthdays/anniversaries to calendar - Completed in v1.7.0

### Data Management
- ✅ **Database Maintenance** (✓ Completed in v1.2): 
  - ✅ Vacuum/optimize database
  - ✅ Check integrity
  - ✅ Repair broken relationships
  - ✅ Remove orphaned records
  - ✅ Remove duplicate relationships
  - ✅ Compact database and reclaim space
- **Batch Operations** (✓ Complete): 
  - ✅ Bulk mark as living (v1.2.0)
  - ✅ Bulk edit place names (v1.3.0): Global Search & Replace
  - ✅ Bulk standardize names (v1.3.0): Name Case Conversion tool
  - ✅ Batch geocoding (v1.5.0): Geocoding Tool
  - ✅ Bulk delete operations (v1.5.3): Not impelemented separately: Available via cascade delete when deleting individuals
  - ✅ Bulk privacy settings (v1.5.3): Mark as living/deceased, clear contact info, clear death dates

---

## 📱 Phase 10: Future Platforms (Deferred)

### 🚫 Mobile Apps (Ambitious - Future)
- **iOS/Android Apps**: Read-only view of database (sync via iCloud/Dropbox)
- **Web Version**: Browser-based interface for viewing only
- **Progressive Web App**: Offline-capable web version

### 🚫 Cloud Sync (Optional - Future)
- **Optional Cloud Backup**: Auto-backup to user's cloud storage
- **Multi-Device Sync**: Keep databases in sync across devices
- **Collaboration Server**: Optional self-hosted server for family collaboration


---

## 📄 Phase 11: Report Export & Templates (✓ Core Features Complete in v1.4.0)

### ✅ Report Export ⭐ PRACTICAL (Completed in v1.4.0)
- ✅ Export reports to PDF format (Family Group Sheet, Descendant, Ancestor, Timeline)
- ✅ Export data to CSV for spreadsheet analysis (People, Timeline, Surnames, Places, Sources)
- ✅ Export reports and website to HTML with embedded CSS
- ✅ Privacy options: Hide sensitive data for living people (birth date, address, phone, email)
- ✅ Complete multi-page website generation with navigation
- ✅ Places Index, Timeline Page, Statistics Dashboard, Source Citations Pages
- ✅ JavaScript real-time search (client-side)
- ✅ Photo & media embedding with base64 encoding

### 🚫 Customizable Report Templates (Optional/Low Priority - Future)
- Custom report templates with user-defined layouts
- Template editor UI
- Save/load template files
- Preview before generating

**Why Low Priority:**
- Complex to implement (template system, UI editor)
- Most users happy with default reports
- Can achieve similar results with export → edit in Word/Excel
- Estimated effort: 3-4 weeks
- **Recommendation:** Defer until user demand justifies the complexity

---

## 🎯 Priority Summary

### ✅ Completed Core Features (v1.0, 1.1, 1.2, 1.3)
1. ✅ Gramps Import - Phase 1 & 2 (Core Data + Media)
2. ✅ Media Support - Complete (blob storage, thumbnails, gallery, library)
3. ✅ Statistics Dashboard
4. ✅ Keyboard Shortcuts (23 shortcuts with full customization)
5. ✅ Additional Reports (Timeline, Duplicates, Conflicts, Ancestor, Descendant)
6. ✅ Geographic Distribution Report
7. ✅ Independent Relationship Calculator - Calculate relationships between any two people with common ancestor analysis
8. ✅ Recent People & Bookmarks - Quick access to recently viewed and bookmarked people
9. ✅ Research To-Do List - Per-person task tracking with priority levels and completion status
10. ✅ Source Citations - Link sources to people with detailed citation management
11. ✅ Research Log - Track research activities, sources checked, and search results
12. ✅ Database Maintenance Tools - Vacuum, integrity check, orphan cleanup, statistics, and analysis
13. ✅ Advanced Search - Multi-field search with filters and export to CSV/JSON/XML (v1.3)
14. ✅ Enhanced Pedigree View - 4-8 generations, zoom, color coding, collapsible branches (v1.3)
15. ✅ Fan Chart - Circular ancestor view with Enhanced Mode and dynamic sync (v1.3)
16. ✅ Quick Actions / Context Menus - Right-click menus across all views (v1.3)
17. ✅ Descendant Chart - Visual tree with Enhanced Mode and dynamic sync (v1.3)
18. ✅ Global Search and Replace - Batch text replacement across all records (v1.3)
19. ✅ Global Name Case Conversion - Fix inconsistent name capitalization with smart handling (v1.3)
20. ✅ HTML Export & Website Generation - Complete multi-page website with privacy controls (v1.4.0)
21. ✅ Places Index, Timeline, Statistics Dashboard, Source Citations Pages (v1.4.0)
22. ✅ JavaScript Search - Real-time client-side search functionality (v1.4.0)
23. ✅ Photo & Media Embedding in HTML exports with base64 encoding (v1.4.0)
24. ✅ PDF Export - Professional PDF generation for all reports (v1.4.0)
25. ✅ CSV Export - Data exports for People, Timeline, Surnames, Places, Sources (v1.4.0)

### ✅ Current Release (v1.6.0)

**✅ Quick Wins, Name Authority, Map Enhancements & Full-Text Search** ⭐ (✓ Completed)

See the "Released: v1.6.0" entry later in this document, or assets/ReleaseNotes.txt, for the complete feature list.

### ✅ Previous Releases

**✅ v1.4.0 - Phase 11** ⭐ (✓ Completed)
- **Phase 11 - HTML Export & Website Generation**

See detailed release notes in assets/ReleaseNotes.txt for complete feature list and usage instructions.

**✅ v1.3 - Phase 8 & 9** ⭐ (✓ Completed)
- **Phase 8 - UX Enhancements** (Advanced Search, Enhanced Pedigree, Fan Chart, Context Menus, Descendant Chart)
- **Phase 9 - Professional Reports & Export Tools** (Date Calculator, Saved Searches, Chart Exports)

**Advanced Search (✓ Completed in v1.3)**
1. ✅ Multi-field search with name, date ranges, places, gender
2. ✅ Boolean filters (living, deceased, has media, sources, todos, bookmarked)
3. ✅ Export results to CSV, JSON, or XML
4. ✅ Keyboard shortcut: Cmd/Ctrl+Shift+F
5. ✅ Accessible from Reports menu and keyboard

**Enhanced Pedigree View (✓ Completed in v1.3)**
1. ✅ Dynamic generation selection (4-8 generations)
2. ✅ Zoom controls (50-200% slider)
3. ✅ Color coding modes (none, gender, living status, data completeness)
4. ✅ Collapsible branches with per-person toggle
5. ✅ Control panel with all settings at top
6. ✅ Expand All button to restore full view

**Fan Chart (✓ Completed in v1.3)**
1. ✅ Circular ancestor visualization in 360-degree layout
2. ✅ Generation selection (3-6 generations)
3. ✅ Gender-based color coding (pink/blue/gray)
4. ✅ Enhanced Mode: Show spouses and children
5. ✅ Dynamic bidirectional synchronization with Family View
6. ✅ Interactive navigation (click any box)
7. ✅ Context menus on all person boxes
8. ✅ Legend and help system
9. ✅ Compact, laptop-friendly window (700x700)

**Quick Actions / Context Menus (✓ Completed in v1.3)**
1. ✅ Right-click context menus on all person boxes (all views)
2. ✅ Navigation shortcuts (Set Focus, View in Fan/Descendant Chart)
3. ✅ Quick actions (Bookmark, To-Dos, Sources, Research Log)
4. ✅ Copy information (Name, ID)
5. ✅ Generate reports (Ancestor, Descendant)
6. ✅ Custom TappableContainer widget for dual-click support

**Descendant Chart (✓ Completed in v1.3)**
1. ✅ Visual tree showing descendants flowing downward
2. ✅ Dynamic generation selection (3-8 generations)
3. ✅ Color coding (gender, living status, data completeness)
4. ✅ Zoom controls (50-200%)
5. ✅ Enhanced Mode: Show spouses grouped with children
6. ✅ Collapsible branches
7. ✅ Dynamic bidirectional synchronization with Family View
8. ✅ Context menus on all person boxes
9. ✅ Multiple marriages clearly indicated

**Global Search and Replace (✓ Completed in v1.3)**
1. ✅ Find and replace text across all records
2. ✅ Search in Birth Place, Death Place, Address, City, State, Country, Notes, or All Place Fields
3. ✅ Case-sensitive option
4. ✅ Preview all matching records before applying changes
5. ✅ Batch replacement for standardizing place names (e.g., "USA" → "United States")
6. ✅ Useful for correcting spelling errors across many records
7. ✅ Accessible from Tools menu
8. ✅ Safe with preview-before-apply workflow

**Global Name Case Conversion (✓ Completed in v1.3)**
1. ✅ Convert names to Proper Case, UPPERCASE, or lowercase
2. ✅ Smart handling of special cases:
   - ✅ McDonald, MacArthur (Mc/Mac prefix capitalization)
   - ✅ O'Brien, O'Connor (apostrophe handling)
   - ✅ van der Berg, von Schmidt (lowercase prefixes)
   - ✅ Roman numerals: I, II, III, IV, V, VI, VII, VIII, IX, X (stay uppercase)
   - ✅ Suffixes: Jr., Sr., Esq., PhD, MD, DDS (proper format with/without periods)
3. ✅ Apply to Given Names only, Surnames only, Both, or Preferred Names
4. ✅ Preview all affected records before applying
5. ✅ Perfect for fixing imported GEDCOM files with "JOHN SMITH" or "stanley i yelnats"
6. ✅ Accessible from Tools menu
7. ✅ Safe with preview-before-apply workflow

**Professional Chart Exports (✓ Completed in v1.3)**
1. ✅ High-quality PDF and PNG exports for all chart types
2. ✅ Pedigree Chart Export:
   - ✅ Columnar, generational layout matching in-app view
   - ✅ Correct Ahnentafel numbering with nil placeholders
   - ✅ Up to 4 generations with proper positioning
   - ✅ Wider root person box (name truncation fix)
   - ✅ Gender-based color coding
3. ✅ Fan Chart Export:
   - ✅ Pedigree-style columnar format for print clarity
   - ✅ Correct ancestor positioning
   - ✅ All generations properly aligned
4. ✅ Descendant Chart Export:
   - ✅ Hierarchical tree structure with proper parent-child lines
   - ✅ Recursive tree building from database
   - ✅ Dynamic box sizing (wider root, default children)
   - ✅ Correct positioning and scaling
5. ✅ Export Features:
   - ✅ Chart overview text (clean, ASCII-only)
   - ✅ High-resolution output
   - ✅ Accessible from all chart views
   - ✅ File save dialogs with correct extensions

**Family Group Sheet (✓ Completed in v1.3)**
1. ✅ Traditional genealogy report format
2. ✅ Married Couple View:
   - ✅ Husband and wife sections with full details
   - ✅ Marriage information (date, place from relationship record)
   - ✅ All children chronologically ordered with:
     * Birth and death dates/places
     * Spouse names
     * Grandchildren listed with birth dates
   - ✅ Multiple marriage support (chronologically ordered)
3. ✅ Parental Family View:
   - ✅ Parents section
   - ✅ Person details
   - ✅ All siblings chronologically ordered
4. ✅ Access Points:
   - ✅ Reports menu → Family Group Sheet
   - ✅ System tray menu → Reports → Family Group Sheet
   - ✅ Right-click any person → Family Group Sheet
   - ✅ Reports toolbar button
   - ✅ Cmd/Ctrl+R → Reports menu
5. ✅ Interactive navigation to all family members

**Enhanced Quick Access Toolbar (✓ Completed in v1.3)**
1. ✅ Six comprehensive popup menu buttons:
   - ✅ **📁 File** (11 items): New, Open, Recent Files (nested submenu), Backup, Maintenance, Restore, Import/Export
   - ✅ **🖼️ Media** (4-5 items): Add, Library, Research Log, Sources, View Media (count)
   - ✅ **🔧 Tools** (3 items): Date Calculator, Search & Replace, Name Case Conversion
   - ✅ **📊 Reports** (6 categories, 24 items): Hierarchical nested submenus
   - ✅ **⚙️ Settings** (6 items): Settings, Shortcuts, Theme options
   - ✅ **❓ Help** (4 items): About, Updates, Help, Demo Database
2. ✅ Hierarchical Reports Structure:
   - ✅ Utilities (3): Advanced Search, Relationship Calculator, Statistics
   - ✅ Lists (5): To-Dos, Bookmarked People, Recent People/Research
   - ✅ Data Quality (7): Sources, Conflicts, Duplicates, Living Status, etc.
   - ✅ Individual Reports (4): Ancestor, Descendant, Family Group Sheet, Timeline
   - ✅ Chart Views (3): Descendant Chart, Fan Chart, Geographic Distribution
   - ✅ Actions (2): Mass Mark Living, Reviewed Items
3. ✅ 100% feature parity with full menus
4. ✅ Cmd/Ctrl+R keyboard shortcut for Reports menu
5. ✅ All menus alphabetically organized within categories

**Enhanced Context Menus (✓ Completed in v1.3)**
1. ✅ View Media in pedigree view right-click menu
2. ✅ Shows media count when available
3. ✅ Quick access to person's photos/documents from any chart view

### ✅ Previous Release (v1.2)

**Phase 6 & Phase 9 - Research Tools & Database Maintenance** ⭐

**Phase 6: Research Tools**
1. ✅ Recent People / Bookmarks (Completed in v1.2)
2. ✅ Research To-Do List (Completed in v1.2)
3. ✅ Source Citations (Completed in v1.2)
4. ✅ Research Log (Completed in v1.2)
5. ✅ Preferred Name Field (Completed in v1.2.1)

**Phase 9: Database Maintenance (✓ Completed in v1.2)** ⭐
1. ✅ Database Maintenance Tools:
   - ✅ Vacuum/optimize database for better performance
   - ✅ Check integrity with SQLite PRAGMA integrity_check
   - ✅ Remove orphaned records (media, relationships without people)
   - ✅ Remove duplicate relationships
   - ✅ Compact database and reclaim space
2. ✅ Database Analysis:
   - ✅ Show database file size and comprehensive statistics
   - ✅ Identify orphaned media and unused sources
   - ✅ Report on relationship consistency
   - ✅ Optimize query performance with ANALYZE
3. ✅ UI Features:
   - ✅ Separate resizable window for maintenance operations
   - ✅ Three-tab interface (Statistics, Maintenance, Analysis)
   - ✅ Asynchronous operations (non-blocking UI)
   - ✅ Detailed reporting with duration tracking
   - ✅ Keyboard shortcut: Cmd/Ctrl+L

### ✅ Completed in v1.3: Phase 8 & 9 - UX Enhancements & Professional Reports

**1. ✅ Advanced Search** ⭐ HIGH VALUE (Completed)
- ✅ Multi-field search (name, dates, places, gender)
- ✅ Date range searches (birth/death year ranges)
- ✅ Place searches (birth/death places with contains matching)
- ✅ Filter by: living status, has media, has sources, has todos, bookmarked
- ✅ Export search results to CSV, JSON, or XML
- ✅ Keyboard shortcut: Cmd/Ctrl+Shift+F
- ✅ Accessible from Reports menu
- ✅ Save search criteria for reuse

**2. ✅ Enhanced Pedigree View** ⭐ HIGH VALUE (Completed)
- ✅ Expand to 4-8 generations dynamically (user selectable)
- ✅ Zoom controls (50% to 200% with slider)
- ✅ Color coding options:
  - ✅ By gender (blue/pink/gray)
  - ✅ By living status (green/gray)
  - ✅ By data completeness (green/yellow/pink for 80%/50%/<50%)
- ✅ Collapsible branches (per-person collapse/expand with ↕ button)
- ✅ Control panel at top (generations, colors, zoom, expand all)
- ✅ All visual indicators preserved (★📷📚📝🔍)
- ✅ Export to PDF/PNG (Completed in v1.3)

**3. ✅ Fan Chart** 🌟 WOW FEATURE (Completed)
- ✅ Circular ancestor visualization in 360-degree layout
- ✅ Interactive boxes (click to navigate to any ancestor)
- ✅ Gender-based color coding (pink/blue/gray)
- ✅ Configurable generation depth (3-6 generations)
- ✅ Enhanced Mode: Show spouses and children alongside ancestors
- ✅ Dynamic bidirectional synchronization with Family View
- ✅ Compact, laptop-friendly layout (700x700 default window)
- ✅ Context menus on all person boxes
- ✅ Beautiful visual representation with adaptive sizing
- ✅ Legend and help system
- ✅ Export to PDF/PNG (Completed in v1.3)

**4. ✅ Quick Actions / Context Menus** ⭐ HIGH VALUE (Completed)
- ✅ Right-click context menus on all person boxes (all views)
- ✅ Navigation shortcuts (Set Focus, View in Fan/Descendant Chart)
- ✅ Quick actions (Bookmark, To-Dos, Sources, Research Log)
- ✅ Copy information (Name, ID to clipboard)
- ✅ Generate reports (Ancestor, Descendant for any person)
- ✅ Universal implementation across Family, Pedigree, Fan, Descendant views
- ✅ Custom TappableContainer widget for dual-click support

**5. ✅ Descendant Chart** 🌟 WOW FEATURE (Completed)
- ✅ Visual tree showing children and future generations
- ✅ Dynamic generations (3-8 selectable)
- ✅ Color coding (gender, living status, data completeness)
- ✅ Zoom controls (50-200%)
- ✅ Enhanced Mode: Show spouses grouped with their children
- ✅ Collapsible branches (focus on specific descendant lines)
- ✅ Dynamic bidirectional synchronization with Family View
- ✅ Context menus on all person boxes
- ✅ Multiple marriages clearly indicated
- ✅ Export to PDF/PNG (Completed in v1.3)

### 🎯 Next Priority: Phase 10 & 11 - Additional Export Formats (v1.4)

**Phase 11: HTML Reports & Privacy Controls** ⭐ HIGH VALUE (✓ Completed in v1.4.0)
1. ✅ HTML report generation for individual reports (Family Group Sheet, Descendants, Ancestors)
2. ✅ Privacy settings for living people (hide completely or show limited information)
3. ✅ Generate complete shareable multi-page HTML family websites
4. ✅ Export individual/family reports to HTML with embedded CSS and photos
5. ✅ Places Index Page with geographic organization
6. ✅ Timeline Page with chronological events and living section
7. ✅ Statistics Dashboard with interactive charts and hyperlinks
8. ✅ Source Citations Page organized by type
9. ✅ JavaScript real-time search (client-side, no server required)
10. ✅ Photo & media embedding with base64 encoding
11. ✅ Enhanced navigation (breadcrumbs, feature cards, folder creation)
12. ✅ PDF export for all reports (Family Group Sheet, Descendant, Ancestor, Timeline)
13. ✅ CSV export for data analysis (People, Timeline, Surnames, Places, Sources)

**Phase 10: Additional Platform Support** (Deferred)
1. 🚫 Mobile companion apps (read-only database view)
2. 🚫 Cloud sync capabilities (optional)
3. ⏳ Cross-platform compatibility enhancements

### ✅ Phase 12: Map Visualization (v1.5.0 - Released January 30, 2026)

**Phase 12: Map View** 🗺️ WOW FEATURE ⭐ HIGH PRIORITY - COMPLETE

**See MAP_IMPLEMENTATION_PLAN.md for detailed technical specifications.**

**Completed Features (v1.5.0):**
1. ✅ **Core Map Integration** (Phase 1) - COMPLETE
   - ✅ OpenStreetMap integration with Fyne UI
   - ✅ Interactive map window with zoom controls (18 levels)
   - ✅ Standalone map view accessible from Person Details
   - ✅ Control panel for marker filters and display options
   - ✅ Internet connectivity checking with user-friendly messages

2. ✅ **Geocoding System** (Phase 2) - COMPLETE
   - ✅ Place name to coordinates conversion using Nominatim API
   - ✅ SQLite database caching to avoid repeated API calls
   - ✅ Batch geocoding tool with progress dialog (Tools → Geocoding Tool)
   - ✅ Rate limiting to respect Nominatim usage policy
   - ✅ Automatic geocoding for existing place names

3. ✅ **Life Event Markers** (Phase 3) - COMPLETE
   - ✅ Birth markers (🟢 green circle)
   - ✅ Death markers (⚫ black circle)
   - ✅ Marriage markers (💒 pink heart)
   - ✅ Click markers to view detailed event information
   - ✅ Toggle marker visibility by event type
   - ✅ Re-center map on specific event types

4. ✅ **Person-Specific Map View** (Phase 4) - COMPLETE
   - ✅ Individual life event visualization
   - ✅ Auto-center on birth location
   - ✅ "Show on Map" button in Person Details dialog
   - ✅ Status bar showing coordinates and zoom level
   - ✅ Clean, optimized rendering with thread-safe UI updates

**Actual Effort:** ~8-10 hours (including debugging and polish)

**Extended Features (v1.5.1 - Released January 31, 2026):**
5. ✅ **Multi-Person & Family Views** (Phase 5) - COMPLETE
   - ✅ All people mode with comprehensive filtering system
   - ✅ Descendants/Ancestors mode showing family expansion/origins
   - ✅ Surname filter for branch-specific visualization
   - ✅ Date range filter (from/to years) for temporal analysis
   - ✅ Living/Deceased status filter
   - ✅ Color-coding by generation (blue→green→red gradient)
   - ✅ Real-time marker statistics display (Births/Deaths/Marriages)
   - ✅ Enhanced UI with two-row control panel
   - ✅ Apply Filters button for explicit control
   - ✅ Smart filtering of unknown/placeholder place names
   - ✅ Heat map overlay (completed in v1.9.1)

6. ✅ **Geographic Reports & Analysis** (Phase 6) - COMPLETE
   - ✅ Geographic statistics in Statistics Dashboard
   - ✅ Migration Distance Report with Haversine calculations
   - ✅ Geographic Hotspots Report (top countries/states/cities)
   - ✅ Cross-Border Families Report (multi-country events)
   - ✅ Unmapped Places Report (geocoding gaps)
   - ✅ New "Geographic Reports" submenu in Reports menu
   - ✅ Distance displayed in kilometers and miles
   - ✅ Birth/death place statistics with percentages

**Actual Effort (Phases 5 & 6):** ~10-12 hours

---

### ✅ Released: v1.6.0 - Quick Wins, Name Authority, Map Enhancements & Full-Text Search (Released August 12, 2026)

**Focus:** High-impact, foundational improvements accumulated over several months of development
and shipped together as a single release: data-entry quality-of-life, complete map life-journey
visualization, and powerful full-text search.

**Backup Reminders** ⭐ HIGH PRIORITY (✓ Complete)
- ✅ Track last backup date in database settings
- ✅ Check on app startup (configurable days threshold, default: 7)
- ✅ Reminder dialog with "Backup Now" option
- ✅ Settings toggle to enable/disable reminders
- ✅ Update tracking when user creates backup via app
- ✅ Prevents data loss through gentle reminders
- ✅ Optimized Settings UI layout (backups at top, clear focus user above search)
- **User Value:** VERY HIGH - Critical data safety feature
- **Actual Effort:** 2-3 hours (including UI refinements)

**Phase 8: Place Autocomplete** ⭐ HIGH PRIORITY (✓ Complete)
- ✅ Inline dropdown for place name entry (clean, dialog-friendly UI)
- ✅ Search existing places in database (birth, death, marriage places)
- ✅ Real-time suggestions as user types (2+ characters)
- ✅ Apply to all place fields (person birth/death, marriage/union)
- ✅ Comprehensive database query (UNION across all place fields)
- ✅ Improves data quality and consistency automatically
- ⏳ Fuzzy matching deferred (works well without it)
- ⏳ GeoNames API integration deferred (database suggestions sufficient)
- **User Value:** VERY HIGH - Daily quality-of-life improvement
- **Actual Effort:** 3-4 hours (including popup→inline redesign)

**Phase 9: Performance & Scalability** ⭐ HIGH PRIORITY (✓ Core Complete)
- ✅ **Database indexing on commonly queried fields** (automatic on migration)
  - ✅ Names (given, surname, preferred)
  - ✅ Dates (birth_date, death_date, birth_year, death_year)
  - ✅ Places (birth_place, death_place, marriage_place)
  - ✅ Filters (is_living, gender, uid)
  - ✅ Relationships (type for spouse/partner queries)
- ✅ **Startup optimization**: Combined backup reminder queries (3 queries → 1)
- ✅ **Query planner optimization**: PRAGMA optimize for smart index usage
- ⏳ Lazy loading for large lists (not needed yet, deferred)
  - People list (load in chunks of 100-200)
  - Media library (paginated loading)
  - Report results (virtual scrolling)
- ✅ Profile current bottlenecks with benchmarking (deferred) (done in v1.7.0)
- ⏳ Memory optimization for large databases (deferred - not needed yet)
- ✅ Background processing for non-critical tasks (deferred) (done in v1.7.0)
- **User Value:** HIGH - Future-proofs for growth, strengthens "fast vs Gramps" competitive advantage
- **Actual Effort:** 2 hours (core indexing complete, advanced features deferred)
- **Performance Results:** ✅ Verified fast on 1,400 people, ready for 10,000+

**Phase 8: Name Authority** ⭐ HIGH PRIORITY (✓ Complete)
- ✅ **Given Name Autocomplete**: Suggests existing given names as you type
  - ✅ Searches all given names and preferred names in database
  - ✅ Shows frequency count for common names (e.g., "John (15)")
  - ✅ Real-time suggestions with 2+ character trigger
  - ✅ Smart ranking: most common names appear first
- ✅ **Surname Autocomplete**: Suggests existing surnames as you type
  - ✅ Searches all surnames in database
  - ✅ Shows frequency count for family names
  - ✅ Helps maintain consistent spelling across family branches
- ✅ **Universal Integration**: Applied to all name entry locations
  - ✅ Person Edit Dialog (main edit screen)
  - ✅ Advanced Search (name criteria fields)
  - ✅ Alternate Names Manager (both add and edit dialogs)
- ✅ **Data Quality Benefits**:
  - ✅ Reduces typos and spelling variations
  - ✅ Encourages consistent name formatting
  - ✅ Makes it easy to use established family names
  - ✅ Improves searchability and reports
- **User Value:** VERY HIGH - Daily quality-of-life improvement, completes Phase 8
- **Actual Effort:** 4-5 hours (including all integration points)

**Phase 7: Map Enhancements** ⭐ HIGH VALUE (✓ Complete)
- ✅ **Marriage Location Markers**: Show all marriage places for a person
  - ✅ 💒 Pink heart markers for each marriage
  - ✅ Click marker to see marriage details with spouse names
  - ✅ Age at marriage displayed in popup
  - ✅ Integrated into person-specific map view
- ✅ **Current Address for Living People**: Show where living people are now
  - ✅ 🟢 Green marker for current address
  - ✅ Uses City/Address/State/Country fields from contact info
  - ✅ Labeled as "Current Address" with "Present" as date
  - ✅ Combines address fields for accurate geocoding
- ✅ **Migration Paths**: Draw lines connecting life events chronologically
  - ✅ Blue lines for deceased: birth → death
  - ✅ Green lines for living: birth → current address
  - ✅ Visual representation of person's life journey
  - ✅ Toggle on/off with "🔀 Migration Paths" checkbox
  - ✅ Paths drawn underneath markers for clarity
- ✅ **Age Display**: Show person's age at each life event
  - ✅ Calculated age shown in marker popups
  - ✅ "Age: 85 years" displayed for death events
  - ✅ Age at marriage also calculated and shown
  - ✅ Handles incomplete dates gracefully
- ✅ **Quick Access**: Already available via context menus
  - ✅ Right-click any person → "View on Map..."
  - ✅ Opens map centered on person's birth location
  - ✅ Available in Family View, Pedigree View, Fan Chart, Descendant Chart
- **User Value:** VERY HIGH - Complete life journey visualization for all people
- **Actual Effort:** 4-5 hours

**Phase 8: Historical Place Names** ⭐ HIGH VALUE (✓ Complete)
- ✅ **Database & Models**: Alternate place name mappings
  - ✅ `alternate_places` table with historical → current mappings
  - ✅ CRUD operations in store
  - ✅ Index on historical names for fast lookups
- ✅ **Management UI**: Tools → Historical Place Names
  - ✅ Add/Edit/Delete place name mappings
  - ✅ Examples: "Salisbury, Rhodesia" → "Harare, Zimbabwe"
  - ✅ Optional year changed and notes fields
  - ✅ Clear instructions and examples in UI
- ✅ **Geocoding Fallback**: Automatic retry with modern name
  - ✅ When historical place not found, tries modern equivalent
  - ✅ Saves successful geocode with note about fallback
  - ✅ Dramatically improves geocoding success rate
- ✅ **Display Helper**: Format place names with context
  - ✅ Helper function `formatPlaceWithHistoricalContext()`
  - ✅ Can be integrated throughout UI as needed
  - ✅ Shows as: "Salisbury, Rhodesia (now Harare, Zimbabwe)"
- **User Value:** VERY HIGH - Maintains historical accuracy while enabling modern functionality
- **Actual Effort:** 5-6 hours

**Phase 9: Automatic Background Geocoding** ⭐ HIGH VALUE (✓ Complete)
- ✅ **Background Service**: Automatic geocoding without user intervention
  - ✅ Starts 10 seconds after app launch
  - ✅ Finds all un-geocoded places in database
  - ✅ Respects 1-second rate limit (Nominatim API requirements)
  - ✅ Runs quietly in background thread
  - ✅ Rechecks every 30 minutes for new places
- ✅ **Smart Place Detection**: Finds all place types
  - ✅ Birth and death places from persons table
  - ✅ Marriage places from relationships table
  - ✅ Current addresses for living people (combines address fields)
  - ✅ Skips already-geocoded and placeholder places
- ✅ **Logging**: Console output for monitoring
  - ✅ Shows start/stop messages
  - ✅ Logs progress: "Successfully geocoded 'Durban, South Africa' (5/10)"
  - ✅ Reports success/failure counts
- ✅ **Lifecycle Management**: Proper start/stop on database changes
  - ✅ Stops old geocoder when switching databases
  - ✅ Starts new geocoder for new database
  - ✅ Thread-safe with mutex protection
- **User Value:** VERY HIGH - "Set it and forget it" - places are automatically geocoded
- **Actual Effort:** 2-3 hours

**UX Improvements** ⭐ HIGH VALUE (✓ Complete)
- ✅ **Map Export to PNG/PDF**: Export maps with all markers and paths
  - ✅ 1920x1080 resolution for presentations and reports
  - ✅ PNG format for web/documents, PDF for printing
  - ✅ Parallel tile downloading with progress dialog
  - ✅ Respects API rate limits (max 10 concurrent requests)
  - ✅ Captures all visible markers, paths, and legend
- ✅ **Map Panning**: Navigate maps with arrow buttons
  - ✅ Four directional arrow buttons (up/down/left/right)
  - ✅ Smooth panning without conflicting with marker clicks
  - ✅ Simpler than drag-based panning (no event conflicts)
- ✅ **Family View Scroll**: Fixed large family display issue
  - ✅ Proper vertical scroll container for families with many children
  - ✅ Window remains resizable and movable
  - ✅ Handles families with 10+ siblings smoothly
- ✅ **Focused Person Context Menu**: Right-click on focused person
  - ✅ Consistent behavior across all views
  - ✅ Same context menu as other family members
- ✅ **Global Search Default**: Changed to "All Place Fields"
  - ✅ More useful default than "Birth Place" only
  - ✅ Finds matches across all location fields
- ✅ **Window Tracking**: Prevent duplicate dialog windows
  - ✅ Global Search & Replace tracks window state
  - ✅ Historical Place Names tracks window state
  - ✅ Brings existing window to front instead of opening duplicates
- ✅ **Geocoding Bug Fix**: Retry with historical names on failures
  - ✅ Checks alternate places even for cached "failed" geocodes
  - ✅ Re-attempts geocoding when user adds historical mappings
- **User Value:** HIGH - Quality-of-life improvements for daily use
- **Actual Effort:** 6-8 hours

**Full-Text Search** ⭐ HIGH VALUE (✓ Complete)
- ✅ **SQLite FTS5 Virtual Table**: Blazing-fast indexed search
  - ✅ Porter stemming for smart matching ("photographer" finds "photo")
  - ✅ Unicode support for international names and places
  - ✅ Automatic index population from existing data
  - ✅ Schema upgrade detection (auto-recreates on enhancement)
- ✅ **Comprehensive Search**: Searches all text fields
  - ✅ Names (given, surname, preferred)
  - ✅ Places (birth, death, address, city, state, country)
  - ✅ **Marriage places** (all marriages for a person)
  - ✅ **Spouse names** (find people by spouse's name)
  - ✅ Notes (full-text search across all person notes)
  - ✅ Contact info (email, phone)
  - ✅ UID (find by unique identifier)
- ✅ **Powerful Query Syntax**: User-friendly but powerful
  - ✅ **AND logic** (default): "Durban South Africa" finds all three words
  - ✅ **OR logic**: "London OR Paris" finds either city
  - ✅ **NOT logic**: "Durban -Natal" excludes results with Natal
  - ✅ **Exact phrases**: "military service" (with quotes)
  - ✅ **Prefix matching**: "photo*" finds photo, photographer, photography
  - ✅ **Complex boolean**: "Durban AND (photographer OR artist)"
  - ✅ **Case insensitive**: All searches ignore case automatically
  - ✅ **In-app help**: Expandable "Advanced Query Syntax" guide
- ✅ **Smart Results Display**: Context-aware result presentation
  - ✅ Shows matched field (e.g., "Notes", "Birth Place", "Marriage Place", "Spouse Name")
  - ✅ Snippet with highlighted match context
  - ✅ Relevance ranking (most relevant results first)
  - ✅ Click to navigate directly to person
- ✅ **UI Integration**: Easy access throughout app
  - ✅ Tools → Full-Text Search menu item
  - ✅ Keyboard shortcut: Cmd/Ctrl+Shift+T
  - ✅ Tools popup menu
  - ✅ Single-instance window (brings to front if already open)
  - ✅ Helpful examples in placeholder text
  - ✅ Quick tips always visible
  - ✅ Expandable advanced syntax reference
- ✅ **Real-time Index Updates**: Always current
  - ✅ Auto-updates FTS index on person create/update/delete
  - ✅ Auto-updates FTS index on relationship create/update/delete
  - ✅ Updates both subject and object persons when relationships change
  - ✅ Rebuild function for manual refresh if needed
- **User Value:** VERY HIGH - Find anything instantly with powerful yet simple query syntax
- **Actual Effort:** 7-8 hours (including relationship indexing and query syntax documentation)

**Total Actual Effort (v1.6.0):** 37-47 hours (Backup Reminders + Place Autocomplete + Performance + Name Authority + Map Enhancements + Historical Places + Auto Geocoding + UX Improvements + Full-Text Search)
**Release Date:** August 12, 2026

---

### ✅ Released: v1.7.0 - Performance & Scalability (Released August 12, 2026)

**Focus:** Close out the remaining Phase 9 performance items — background processing for
long-running operations and eliminating N+1 query patterns in the two full-database list views.

**Background Processing** ⭐ HIGH VALUE (✓ Complete)
- ✅ GEDCOM/GenoPro/Gramps import (into current database or a newly created one) now runs on a
  background goroutine with an indeterminate progress dialog instead of freezing the UI
- ✅ GEDCOM export (entire database or branch-only) runs in the background with progress feedback
- ✅ Database backup (including optional media zips) runs in the background
- ✅ Database restore (zip extraction + file copy) runs in the background
- ✅ Shared `runWithProgress` helper reuses the existing goroutine + `fyne.Do` pattern already
  proven in the Geocoding Tool and Map Export features
- **User Value:** VERY HIGH - Large imports/exports/backups no longer lock up the application

**Large Database Optimization: Batch Person Indicators** ⭐ HIGH VALUE (✓ Complete)
- ✅ New `Store.GetPersonIndicators()` batch query replaces per-row `CountPendingTodosForPerson` /
  `CountCitationsForPerson` / `CountResearchLogsForPerson` / `GetMediaForPerson` calls with 4
  aggregate queries total
- ✅ Applied to the main People list and the Individual View table — the two views that render
  every person in the database (as opposed to one family or a bounded number of generations)
- ✅ A full list render goes from O(N × 4) single-row queries to O(N) + 4, regardless of database
  size
- **User Value:** HIGH - Keeps the two full-database views fast as people count grows toward
  10,000+

**Advanced Map Features: Timeline Slider & Measure Tool** ⭐ HIGH VALUE (✓ Complete)
- ✅ **Timeline Slider**: Time-lapse the map to a selected year
  - ✅ Drag to filter markers/paths to events on or before the selected year
  - ✅ Range auto-populates from the currently loaded markers
  - ✅ Live year label while dragging, map redraws on release (avoids re-triggering tile loads on every drag tick)
- ✅ **Measure Tool**: Click two points on the map to see the distance between them
  - ✅ 📏 Measure toggle button; click once for point A, again for point B
  - ✅ Distance shown in both km and miles, reusing the existing Haversine `CalculateDistance` helper
  - ✅ Third click starts a fresh measurement
- ⏳ Heat map overlay and animated paths deferred to a follow-up (heavier rendering/animation work, not bundled here)
- **User Value:** HIGH - Two of the four "Advanced Map Features" polish items from Phase 7, reusing existing filter and distance-calculation code
- **Actual Effort:** ~3-4 hours

**Life Events** ⭐ HIGH VALUE (✓ Complete)
- ✅ Generic per-person life events: immigration, occupation, military service, education, religious events, naturalization, or any free-text type
- ✅ **📅 Manage Life Events** button in the Person Edit dialog and Family View, matching the existing per-person manager pattern (Research To-Do, Sources, Research Log)
- ✅ Add/Edit dialog reuses the Smart Date Entry widget (calendar picker + validation) and Place Autocomplete
- ✅ Life Events with a place show up on the Map View (new 📅 purple marker type, toggleable filter checkbox) and in the Timeline View, once geocoded
- ✅ Both the manual Geocoding Tool and the automatic Background Geocoding service now scan event places, so new events get geocoded without any extra steps
- ✅ Optional End Date field for events with a duration (e.g. military service), shown as a "1978 – 1982" range in the Life Events card and Map View popup
- ✅ Family Group Sheet (Fyne view, HTML export, and PDF export) shows a chronological "Life Events" section for husband/wife, respecting the same living-person privacy settings as the rest of the report
- ✅ Added to the Timeline CSV export, the family website Timeline page and person pages in v1.8.0 (respecting living-person privacy)
- ⏳ Still not included in Ancestor/Descendant Reports - intentionally terse one-liners
- **Note:** Built on top of a fully-defined `events` table + `Event` model that existed in the schema but was never wired up to any UI - deliberately scoped to one-off life events only, not a residence/move-history tracker (decided not worth the upkeep for most people)
- **User Value:** HIGH - Fills a real gap for anyone whose life (or ancestor's life) doesn't fit neatly into birth/marriage/death
- **Actual Effort:** ~5-6 hours

**Map: Jump to Event** ⭐ HIGH VALUE (✓ Complete)
- ✅ New "📍 Jump to Event..." button lists every geocoded event for the current person (birth, death, every marriage, every Life Event) sorted chronologically
- ✅ Clicking an entry recenters the map on that location, zooming in if needed, so a single event stands out rather than blending into a cluster of nearby pins
- **User Value:** MEDIUM-HIGH - Makes newly-added markers (Life Events especially) actually discoverable instead of easy to miss at the wrong zoom level
- **Actual Effort:** ~1 hour

**Hide All / Show All Windows** ⭐ HIGH VALUE (✓ Complete)
- ✅ "Hide All Windows" / "Show All Windows" in the File menu and system tray menu, covering the main window and every open secondary window
- ✅ Rebuilt on `fyne.App.Driver().AllWindows()` instead of the old manually-maintained window registry (which only covered 5 of ~30+ secondary window types) - every window is covered automatically, including ones added in the future, with zero per-window registration needed
- ✅ Show All restores exactly the set Hide All hid, falling back to just the main window if nothing was hidden via Hide All (e.g. the OS merely minimized it)
- **Note:** A prior Hide-All implementation was removed in this same codebase after a documented Fyne/macOS crash when hiding the main window. Rebuilt using the same `Driver().AllWindows()` + hide/show-wrapper pattern already proven safe in sibling apps (KrankyBearGitExplorer, KrankyBearScreenSnap, KrankyBearExecutor) rather than the removed approach
- **User Value:** HIGH - Standard window-management convenience across the KrankyBear app family
- **Actual Effort:** ~2 hours

**Calendar Export (.ics)** ⭐ HIGH VALUE (✓ Complete) — closes out Phase 9 "Calendar Integration"
- ✅ Export birthdays and wedding anniversaries as a standard iCalendar file, importable into Calendar/Outlook/Google Calendar as yearly recurring events
- ✅ Reuses the existing `ParseGenealogyDate` helper for month/day extraction; entries with only a year known (no day/month) are correctly skipped rather than silently defaulting to a bogus "January 1st" event
- ✅ "Export Calendar (.ics)..." in the Reports/Actions popup menu, next to the existing CSV exports
- **User Value:** HIGH - Get family birthdays/anniversaries into the calendar app you already use, no manual re-entry
- **Actual Effort:** ~2 hours

**Change Tracking / Audit Log** ⭐ HIGH VALUE (✓ Complete) — partial Phase 7 "Collaboration & Sharing"
- ✅ Persistent, append-only log of person edits, deletions, and relationship changes - survives an app restart, unlike the in-memory Undo/Redo buffer
- ✅ Hooks directly into the existing Undo/Redo instrumentation (`RecordEditPerson`/`RecordDeletePerson`/`RecordAddRelationship`/`RecordDeleteRelationship`) rather than adding parallel tracking code throughout the UI
- ✅ "View Audit Log..." in the Edit menu (window menu bar and system tray)
- **User Value:** MEDIUM-HIGH - Answers "who changed this and when" after the fact, without needing the undo stack to still be in memory
- **Actual Effort:** ~2-3 hours

**Online Search Quick Links** ⭐ MEDIUM VALUE (✓ Complete) — partial Phase 9 "Integration"
- ✅ Right-click any person → "Search Online" → "Search Ancestry.com" / "Search FamilySearch.org", opens the default browser pre-filled with the person's name and birth year
- ✅ Reuses `fyne.CurrentApp().OpenURL()`, the same browser-opening mechanism already used for every other external link in the app
- **Note:** Best-effort convenience links - Ancestry/FamilySearch's search query parameters are third-party and outside this app's control, so exact result relevance may shift if those sites change their URL scheme
- **User Value:** MEDIUM - One less copy/paste/retype step when cross-referencing a person on a major genealogy site
- **Actual Effort:** ~1 hour

**Total Actual Effort (v1.7.0):** ~21-25 hours
**Release Date:** August 12, 2026

---

### ✅ Released: v1.7.1 - Dependency Update (September 1, 2026)
- ✅ Minor release: Fyne and dependency updates only, no new features

---

### ✅ Released: v1.8.0 - GEDCOM Merge (October 28, 2026)

**GEDCOM Merge** ⭐ HIGH VALUE (✓ Complete) — closes out Phase 7 "GEDCOM Merge"
- ✅ File → Merge GEDCOM...: import another GEDCOM into the current database and resolve overlaps in a side-by-side review window
- ✅ Each incoming person is classed as exact match, likely match or new; the user chooses add, merge into an existing person, or skip, with per-field choices for conflicts
- ✅ Relationships are remapped to the resolved people without duplicates; the whole merge rolls back if anything fails
- ✅ Automatic pre-merge backup in a `merge-backups` folder, cleaned up after 14 days at launch
- ✅ Shared `internal/dedupe` matching package (surname-sound index, gender/death/place/UID signals) now also drives the Duplicates report
- ✅ Photo Timeline, batch photo import and EXIF Date Taken (new `internal/exifdate` reader, no new dependency)
- ✅ Map marker popups have a Street View button (opens Google Street View in the browser)
- ✅ Life Events now in the Timeline CSV, website Timeline page and person pages
- ✅ Duplicate merge rebuilt as a single transaction that moves relationships, events, citations, media, alternate names, to-dos and research logs
- ✅ GEDCOM parsing split from database writing; fixes for multi-word surnames, CONC/CONT notes, alias names and byte-order marks
- ✅ Sources, citations and alternate names are imported and merged (existing sources reused, no duplicates on re-merge)
- ⏳ Media embedded in a GEDCOM file (OBJE) is still not read
- ✅ Imports infer living status (no death information and born within 100 years)

---

### 🚧 In progress: v1.9.0 - Write Dates into Photos

**EXIF date writing** (✓ implemented, awaiting release)
- ✅ Edit Media can write Date Taken into a JPEG's EXIF data (`internal/exifdate.SetDate`): in place when the photo already has a date (time of day kept), or by inserting a minimal EXIF block for scans with none
- ✅ Database-stored photos are updated directly; linked files are never modified - a "-dated" copy is saved beside the original and the record can optionally be relinked to it
- ✅ Image data is byte-for-byte unchanged; output is read back and cross-checked against Apple ImageIO
- ✅ **Save to File**: any stored (or linked) media can be saved back to disk from the Media Library and both viewers; saving a JPEG reports the EXIF date read back from the saved bytes, and the viewers show the photo's EXIF date next to the record's Date Taken
- ⏳ JPEGs that have EXIF but no date-taken tag are declined (adding one means rewriting camera data structures); PNG/WebP/HEIC are not supported
- ✅ **Batch import takes videos** (MP4/M4V/MOV) as well as photos, with total-size info and a large-database warning; **clicking a name ticks its checkbox** in the Photo Timeline and the people lists (`tapLabel`)
- ✅ **Video thumbnails**: a real frame (about 1s in, rotated upright) for H.264 MP4/MOV videos, pure Go, no ffmpeg (`internal/videothumb`, using MIT-licensed `Eyevinn/hi264` + `Eyevinn/mp4ff`); made on add, plus a "Video Thumbnails..." backfill for existing videos. HEVC and fragmented MP4 keep the placeholder. `.m4v` is now an accepted video type, and every display-matrix orientation (rotations, flips, transpose) is handled
- ✅ **Bulk Set / Write Dates**: tick photos in the Photo Timeline, then set one date on all of them and/or write their dates into EXIF; live preview, safety backup, linked originals never modified (dated copies, optional relink), per-item failure isolation

**Password-Protected Databases** (✅ production ready: in daily use since it was added, with set/change/remove exercised and no issues; the experimental label has been dropped)
- ✅ Optional encryption via SQLCipher (`github.com/sjzar/go-sqlcipher` v0.0.5, pinned); plain databases keep the existing engine unchanged, so only protected ones use SQLCipher
- ✅ Set / change / remove password (File > Database Password...): converts to a new verified file and keeps the original beside it
- ✅ Password asked once per open/switch and at start-up when the last database is protected; min 4 characters with a strength hint toward 8+
- ✅ Private, cleaned-up temp folder for media opened from the database; lock marker in the title; backups checkpoint the WAL first
- ✅ Store tests run on both engines; real-data checks on copies of the test databases
- ⏳ Needs `-tags sqlite_fts5` on every build (build scripts updated); Windows and Linux builds are untested
- ⏳ "New Database..." and imports into a new database always create plain databases (set a password afterwards)
- ✅ Driver is a young third-party fork whose README says "not rigorously tested"; real-world use has been reliable, so the in-app "experimental" wording was replaced by a plain backup / lost-password warning

---

### ✅ v1.9.1 - Map Heat Map & Animation

- ✅ **Heat Map overlay** (`ui/map_heatmap.go`): density of the markers currently shown, drawn over the tiles and under paths/markers; blue/green (few) to yellow/red (many); follows all filters and the timeline; included in PNG/PDF export
- ✅ **Play / Pause** beside the timeline slider: steps year by year over about 15 seconds, drag the slider to take over; stops when the window closes
- ✅ **Journey paths**: each person's birth, marriages, life events and moves are joined in date order (`chronologicalPath`) with direction arrows; every leg grows between its two years while the timeline moves (`pathGrowth`); paths are clipped to the map (`clipLine`)
- ✅ **Map fills the window**: viewport follows the window size (`mapAreaLayout`) and redraws after resizing/maximising
- ✅ Password Protection declared production ready; "experimental" wording removed
- ⏳ Not done: animation does not yet capture to GIF/video; historical overlays remain deferred

---

### 📋 Remaining Work (Consolidated)

**Legend:** ✅ done · ⏳ planned or deferred · 🚫 won't do

**Done**
1. ✅ **Advanced Map Features** (Phase 7): heat map overlay and animated timeline/paths - implemented in v1.9.1 (see above)
2. ✅ **Export the map animation as a GIF** (v1.9.2): `ui/map_gif.go` renders each timeline year off-screen (tiles, heat map, growing journeys, year label) with a shared median-cut palette and writes it with the standard library `image/gif`; progress dialog with Cancel
3. ✅ **Geocoding status in the Map window** (v1.9.2): "⚠ N places not on the map" button explains places waiting to be looked up vs looked up and not found, who they affect, with "Look Up Now"

✅ **Password Protection** (Phase 7): SQLCipher encryption, production ready (no longer experimental)

**Next up (planned, in priority order)**
1. 🔶 **GEDCOM media and life events (OBJE)** (v1.10.0): export now writes life events, sources, citations, alternate names and media (none / linked by full path / copied beside the file with relative paths); import and merge read life events, sources and OBJE media. The Gramps database import was extended the same way and several bugs fixed (dates, marriages, notes, gender). Round trip and the Gramps example database are tested; **still to test GEDCOM files exported from real Gramps (Windows)**
2. ✅ **Persistent map tile cache on disk** (v1.10.0): `ui/map_tile_store.go`, one disk-backed tile source shared by the map and the PNG/PDF/GIF exports. Tiles saved under the OS cache folder, re-checked after 7 days with conditional requests, still shown offline, trimmed to 500 MB; "Cache" button in the map shows size and clears it
3. ✅ **Animate all people coloured by family branch**: colour pins and paths by descent from chosen ancestors (handles cousin marriages), with a colour key on GIF/PNG exports

**Optional / low priority**
- ⏳ **HEVC/H.265 video thumbnails** (iPhone "High Efficiency" mode). H.264 thumbnails are done; HEVC would need a pure-Go HEVC decoder (e.g. `gen2brain/h265`). Not vital: only if the effort proves small

**Deferred (revisit only if needed)**
- ⏳ Lazy Loading for large datasets: profiling in v1.7.0 showed the bottleneck was per-row queries, not the data load; revisit well past 10,000 people
- ⏳ Historical map overlays (borders in different eras)
- ⏳ Fuzzy place matching and GeoNames integration (database suggestions are sufficient)
- ⏳ Internationalization (see below)

**🚫 Won't Do**
- 🚫 Import from other formats (Family Tree Maker, Ancestry, MyHeritage, etc.): GEDCOM import covers them
- 🚫 Gramps advanced import (source citations, events, research logs)
- 🚫 Census Data Import and DNA Integration (no stable third-party import APIs)
- 🚫 Collaborative Editing / lock mechanism (expected use is single user)
- 🚫 Mobile apps, Web/PWA version, Cloud Sync, Collaboration Server (80-100+ hours each)
- 🚫 Customizable Report Templates (export to HTML/CSV and edit instead)
- 🚫 AI-assisted features: Relationship Suggestions, smart predictions, ML duplicate detection, online record matching
- 🚫 Face tagging, document scanning integration, OCR
- 🚫 3D terrain, weather data and travel-time estimates on the map

---

## 🌍 Future Considerations (Not Scheduled)

### Internationalization (i18n) & Language Packs

**Strategic Approach:** Build the best genealogy app first, then make it accessible to more languages.

**When to Revisit:**
- User demand emerges (3+ requests from non-English users)
- After v1.8-1.9 when major features are mature
- Identified market opportunity in specific international genealogy communities
- Natural lull between major feature releases

**Phased Implementation Plan:**
1. **Phase 1: Infrastructure** (10-15 hours)
   - Set up translation framework (Fyne i18n support)
   - Extract menu items only (~50-100 strings)
   - Add 1-2 languages (Spanish, French)
   - Language selector in Settings
   - Test user interest/feedback

2. **Phase 2: Full UI Coverage** (40-60 hours)
   - Extract all UI strings (buttons, labels, dialogs)
   - Expand to 3-5 common languages
   - Handle date/number formatting
   - UI layout adjustments for text expansion

3. **Phase 3: Complete Localization** (60-80 hours)
   - All reports and exports
   - Help text and tooltips
   - Error messages and notifications
   - Community contribution system

**Priority Languages for Genealogy:**
- Spanish (Latin America, Spain)
- French (France, Canada, Belgium)
- German (Germany, Austria, Switzerland)
- Portuguese (Brazil, Portugal)
- Italian, Polish, Dutch, Chinese (based on demand)

**Development Guidelines (Current):**
- Keep string externalization in mind during development
- Avoid deeply embedding UI text in business logic
- Keep messages/labels organized near top of files
- Makes future extraction easier without slowing current development

**Total Estimated Effort:** 110-155 hours (full implementation)
**Recommended Start:** After v1.8+ when feature set stabilizes

---

## 📝 Notes

**Design Principles:**
- **Simplicity First**: Don't replicate every feature of Gramps/GenoPro/others if it adds complexity
- **Modern UX**: Fast, intuitive, beautiful interface
- **Single-File Portability**: Database (+ embedded media) should be one file for easy backup
- **Standards Compliance**: GEDCOM compatibility for interoperability
- **Cross-Platform**: Must work identically on Mac, Windows, Linux

**Performance Targets:**
- App launch: < 2 seconds
- Database load (1000 people): < 1 second
- View switching: < 200ms
- Search results: < 500ms

**Success Metrics:**
- Faster than Gramps for all operations
- More intuitive than PAF
- Feature-complete enough to replace both for 90% of users

---

*Last Updated: October 28, 2026 - Added v1.7.1 (dependency update), marked out-of-scope items as Won't Do (🚫), and consolidated the duplicated future-release sections into one "Remaining Work" list. GEDCOM Merge released in v1.8.0; next planned: optional Password Protection.*

*Updated December 10, 2026 - Password Protection declared production ready (experimental label removed); Advanced Map Features (heat map, animation) is now the top planned item and HEVC thumbnails are optional/low priority.*
