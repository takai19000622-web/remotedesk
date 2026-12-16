package input

// KeyMapping maps a browser KeyboardEvent.code string to a Windows hardware ScanCode,
// Virtual Key (VK) fallback, and whether KEYEVENTF_EXTENDEDKEY is required.
type KeyMapping struct {
	ScanCode uint16
	VK       uint16
	Extended bool
}

// LookupKeyCode resolves a browser KeyboardEvent.code to a Windows KeyMapping.
func LookupKeyCode(code string) (KeyMapping, bool) {
	m, ok := browserCodeToWin[code]
	return m, ok
}

// ShortcutSequence returns the sequence of KeyboardEvent.code keys to press and release
// for a predefined high-level shortcut name.
func ShortcutSequence(name string) []string {
	switch name {
	case "win_d":
		return []string{"MetaLeft", "KeyD"}
	case "alt_tab":
		return []string{"AltLeft", "Tab"}
	case "alt_f4":
		return []string{"AltLeft", "F4"}
	case "task_manager":
		return []string{"ControlLeft", "ShiftLeft", "Escape"}
	case "ctrl_c":
		return []string{"ControlLeft", "KeyC"}
	case "ctrl_v":
		return []string{"ControlLeft", "KeyV"}
	case "ctrl_x":
		return []string{"ControlLeft", "KeyX"}
	case "ctrl_a":
		return []string{"ControlLeft", "KeyA"}
	case "ctrl_z":
		return []string{"ControlLeft", "KeyZ"}
	case "win_e":
		return []string{"MetaLeft", "KeyE"}
	case "win_r":
		return []string{"MetaLeft", "KeyR"}
	case "print_screen":
		return []string{"PrintScreen"}
	default:
		return nil
	}
}

// Standard AT Set 1 scan codes used by Windows SendInput (KEYEVENTF_SCANCODE).
var browserCodeToWin = map[string]KeyMapping{
	"Escape":       {ScanCode: 0x01, VK: 0x1B},
	"Digit1":       {ScanCode: 0x02, VK: 0x31},
	"Digit2":       {ScanCode: 0x03, VK: 0x32},
	"Digit3":       {ScanCode: 0x04, VK: 0x33},
	"Digit4":       {ScanCode: 0x05, VK: 0x34},
	"Digit5":       {ScanCode: 0x06, VK: 0x35},
	"Digit6":       {ScanCode: 0x07, VK: 0x36},
	"Digit7":       {ScanCode: 0x08, VK: 0x37},
	"Digit8":       {ScanCode: 0x09, VK: 0x38},
	"Digit9":       {ScanCode: 0x0A, VK: 0x39},
	"Digit0":       {ScanCode: 0x0B, VK: 0x30},
	"Minus":        {ScanCode: 0x0C, VK: 0xBD},
	"Equal":        {ScanCode: 0x0D, VK: 0xBB},
	"Backspace":    {ScanCode: 0x0E, VK: 0x08},
	"Tab":          {ScanCode: 0x0F, VK: 0x09},
	"KeyQ":         {ScanCode: 0x10, VK: 0x51},
	"KeyW":         {ScanCode: 0x11, VK: 0x57},
	"KeyE":         {ScanCode: 0x12, VK: 0x45},
	"KeyR":         {ScanCode: 0x13, VK: 0x52},
	"KeyT":         {ScanCode: 0x14, VK: 0x54},
	"KeyY":         {ScanCode: 0x15, VK: 0x59},
	"KeyU":         {ScanCode: 0x16, VK: 0x55},
	"KeyI":         {ScanCode: 0x17, VK: 0x49},
	"KeyO":         {ScanCode: 0x18, VK: 0x4F},
	"KeyP":         {ScanCode: 0x19, VK: 0x50},
	"BracketLeft":  {ScanCode: 0x1A, VK: 0xDB},
	"BracketRight": {ScanCode: 0x1B, VK: 0xDD},
	"Enter":        {ScanCode: 0x1C, VK: 0x0D},
	"ControlLeft":  {ScanCode: 0x1D, VK: 0xA2},
	"KeyA":         {ScanCode: 0x1E, VK: 0x41},
	"KeyS":         {ScanCode: 0x1F, VK: 0x53},
	"KeyD":         {ScanCode: 0x20, VK: 0x44},
	"KeyF":         {ScanCode: 0x21, VK: 0x46},
	"KeyG":         {ScanCode: 0x22, VK: 0x47},
	"KeyH":         {ScanCode: 0x23, VK: 0x48},
	"KeyJ":         {ScanCode: 0x24, VK: 0x4A},
	"KeyK":         {ScanCode: 0x25, VK: 0x4B},
	"KeyL":         {ScanCode: 0x26, VK: 0x4C},
	"Semicolon":    {ScanCode: 0x27, VK: 0xBA},
	"Quote":        {ScanCode: 0x28, VK: 0xDE},
	"Backquote":    {ScanCode: 0x29, VK: 0xC0},
	"ShiftLeft":    {ScanCode: 0x2A, VK: 0xA0},
	"Backslash":    {ScanCode: 0x2B, VK: 0xDC},
	"KeyZ":         {ScanCode: 0x2C, VK: 0x5A},
	"KeyX":         {ScanCode: 0x2D, VK: 0x58},
	"KeyC":         {ScanCode: 0x2E, VK: 0x43},
	"KeyV":         {ScanCode: 0x2F, VK: 0x56},
	"KeyB":         {ScanCode: 0x30, VK: 0x42},
	"KeyN":         {ScanCode: 0x31, VK: 0x4E},
	"KeyM":         {ScanCode: 0x32, VK: 0x4D},
	"Comma":        {ScanCode: 0x33, VK: 0xBC},
	"Period":       {ScanCode: 0x34, VK: 0xBE},
	"Slash":        {ScanCode: 0x35, VK: 0xBF},
	"ShiftRight":   {ScanCode: 0x36, VK: 0xA1},
	"NumpadMultiply": {ScanCode: 0x37, VK: 0x6A},
	"AltLeft":      {ScanCode: 0x38, VK: 0xA4},
	"Space":        {ScanCode: 0x39, VK: 0x20},
	"CapsLock":     {ScanCode: 0x3A, VK: 0x14},
	"F1":           {ScanCode: 0x3B, VK: 0x70},
	"F2":           {ScanCode: 0x3C, VK: 0x71},
	"F3":           {ScanCode: 0x3D, VK: 0x72},
	"F4":           {ScanCode: 0x3E, VK: 0x73},
	"F5":           {ScanCode: 0x3F, VK: 0x74},
	"F6":           {ScanCode: 0x40, VK: 0x75},
	"F7":           {ScanCode: 0x41, VK: 0x76},
	"F8":           {ScanCode: 0x42, VK: 0x77},
	"F9":           {ScanCode: 0x43, VK: 0x78},
	"F10":          {ScanCode: 0x44, VK: 0x79},
	"NumLock":      {ScanCode: 0x45, VK: 0x90, Extended: true},
	"ScrollLock":   {ScanCode: 0x46, VK: 0x91},
	"Numpad7":      {ScanCode: 0x47, VK: 0x67},
	"Numpad8":      {ScanCode: 0x48, VK: 0x68},
	"Numpad9":      {ScanCode: 0x49, VK: 0x69},
	"NumpadSubtract": {ScanCode: 0x4A, VK: 0x6D},
	"Numpad4":      {ScanCode: 0x4B, VK: 0x64},
	"Numpad5":      {ScanCode: 0x4C, VK: 0x65},
	"Numpad6":      {ScanCode: 0x4D, VK: 0x66},
	"NumpadAdd":    {ScanCode: 0x4E, VK: 0x6B},
	"Numpad1":      {ScanCode: 0x4F, VK: 0x61},
	"Numpad2":      {ScanCode: 0x50, VK: 0x62},
	"Numpad3":      {ScanCode: 0x51, VK: 0x63},
	"Numpad0":      {ScanCode: 0x52, VK: 0x60},
	"NumpadDecimal": {ScanCode: 0x53, VK: 0x6E},
	"F11":          {ScanCode: 0x57, VK: 0x7A},
	"F12":          {ScanCode: 0x58, VK: 0x7B},

	// Extended keys
	"NumpadEnter":  {ScanCode: 0x1C, VK: 0x0D, Extended: true},
	"ControlRight": {ScanCode: 0x1D, VK: 0xA3, Extended: true},
	"NumpadDivide": {ScanCode: 0x35, VK: 0x6F, Extended: true},
	"PrintScreen":  {ScanCode: 0x37, VK: 0x2C, Extended: true},
	"AltRight":     {ScanCode: 0x38, VK: 0xA5, Extended: true},
	"Home":         {ScanCode: 0x47, VK: 0x24, Extended: true},
	"ArrowUp":      {ScanCode: 0x48, VK: 0x26, Extended: true},
	"PageUp":       {ScanCode: 0x49, VK: 0x21, Extended: true},
	"ArrowLeft":    {ScanCode: 0x4B, VK: 0x25, Extended: true},
	"ArrowRight":   {ScanCode: 0x4D, VK: 0x27, Extended: true},
	"End":          {ScanCode: 0x4F, VK: 0x23, Extended: true},
	"ArrowDown":    {ScanCode: 0x50, VK: 0x28, Extended: true},
	"PageDown":     {ScanCode: 0x51, VK: 0x22, Extended: true},
	"Insert":       {ScanCode: 0x52, VK: 0x2D, Extended: true},
	"Delete":       {ScanCode: 0x53, VK: 0x2E, Extended: true},
	"MetaLeft":     {ScanCode: 0x5B, VK: 0x5B, Extended: true},
	"MetaRight":    {ScanCode: 0x5C, VK: 0x5C, Extended: true},
	"ContextMenu":  {ScanCode: 0x5D, VK: 0x5D, Extended: true},
}
