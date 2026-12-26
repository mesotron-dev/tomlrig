// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

func syntaxErr(source string, line int, key, msg string) error {
	return &ParseError{
		Source:  source,
		Key:     key,
		Message: msg,
		Err:     ErrSyntax,
		Line:    line,
	}
}

type lineScanner struct {
	rest   string
	lineNo int
	eof    bool
}

func (s *lineScanner) next() (line string, hasLF, ok bool) {
	if s.eof {
		return "", false, false
	}
	s.lineNo++
	line, s.rest, hasLF = strings.Cut(s.rest, "\n")
	s.eof = !hasLF
	return line, hasLF, true
}

type parser struct {
	doc                 *Document
	unopenedParents     map[string]struct{}
	curTbl              *table
	curName             string
	sc                  lineScanner
	curHasPriorSubtable bool
}

func parse(source, home string, homeFn func() (string, error), r io.Reader) (*Document, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r, MaxConfigBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", source, err)
	}
	if len(rawBytes) > MaxConfigBytes {
		return nil, &ParseError{
			Source:  source,
			Message: fmt.Sprintf("config exceeds %d bytes", MaxConfigBytes),
			Err:     ErrTooLarge,
		}
	}
	if !utf8.Valid(rawBytes) {
		return nil, syntaxErr(source, 0, "", "configuration is not valid UTF-8")
	}

	rootTbl := &table{entries: make(map[string]*entry)}
	doc := &Document{
		source: source,
		home:   home,
		homeFn: homeFn,
		tables: map[string]*table{"": rootTbl},
	}

	p := parser{
		doc:    doc,
		curTbl: rootTbl,
		sc:     lineScanner{rest: string(rawBytes)},
	}

	for rawLine, hasLF, ok := p.sc.next(); ok; rawLine, hasLF, ok = p.sc.next() {
		cleaned, cErr := stripComment(rawLine, hasLF)
		if cErr != nil {
			return nil, syntaxErr(source, p.sc.lineNo, "", cErr.Error())
		}
		line := trimWS(cleaned)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if tErr := p.addTable(line); tErr != nil {
				return nil, tErr
			}
			continue
		}
		if kvErr := p.parseKeyValue(line); kvErr != nil {
			return nil, kvErr
		}
	}

	return doc, nil
}

func (p *parser) addTable(line string) error {
	lineNo := p.sc.lineNo
	hdr, err := parseTableHeader(line)
	if err != nil {
		return syntaxErr(p.doc.source, lineNo, "", err.Error())
	}
	if conflictKey := p.findKeyConflict(hdr); conflictKey != "" {
		return syntaxErr(p.doc.source, lineNo, "", fmt.Sprintf("table [%s] conflicts with key %q", hdr, conflictKey))
	}
	if _, dup := p.doc.tables[hdr]; dup {
		return syntaxErr(p.doc.source, lineNo, "", fmt.Sprintf("duplicate table header [%s]", hdr))
	}
	_, p.curHasPriorSubtable = p.unopenedParents[hdr]
	p.recordUnopenedAncestors(hdr)

	tbl := &table{
		entries:  make(map[string]*entry),
		line:     lineNo,
		explicit: true,
	}
	p.doc.tables[hdr] = tbl
	p.curTbl = tbl
	p.curName = hdr
	return nil
}

func (p *parser) findKeyConflict(hdr string) string {
	parent := ""
	for i := 0; i <= len(hdr); i++ {
		if i < len(hdr) && hdr[i] != '.' {
			continue
		}
		prefix := hdr[:i]
		seg := prefix
		if parent != "" {
			seg = prefix[len(parent)+1:]
		}
		if tbl, ok := p.doc.tables[parent]; ok {
			if _, exists := tbl.entries[seg]; exists {
				return prefix
			}
		}
		parent = prefix
	}
	return ""
}

func (p *parser) recordUnopenedAncestors(hdr string) {
	for i := range len(hdr) {
		if hdr[i] == '.' {
			anc := hdr[:i]
			if _, opened := p.doc.tables[anc]; !opened {
				if p.unopenedParents == nil {
					p.unopenedParents = make(map[string]struct{})
				}
				p.unopenedParents[anc] = struct{}{}
			}
		}
	}
}

func (p *parser) hasSubtableConflict(key string) (string, bool) {
	if !p.curHasPriorSubtable {
		return "", false
	}
	scope := p.curName + "." + key
	_, inTables := p.doc.tables[scope]
	_, inParents := p.unopenedParents[scope]
	return scope, inTables || inParents
}

func (p *parser) parseKeyValue(line string) error {
	lineNo := p.sc.lineNo
	rawKey, rawVal, hasEq := strings.Cut(line, "=")
	if !hasEq || rawKey == "" {
		return syntaxErr(p.doc.source, lineNo, "", fmt.Sprintf("expected key = value, got %q", line))
	}
	key := trimWS(rawKey)
	valRaw := trimWS(rawVal)
	if !isValidBareKey(key) {
		return syntaxErr(p.doc.source, lineNo, "", fmt.Sprintf("invalid key %q", key))
	}
	if valRaw == "" {
		return syntaxErr(p.doc.source, lineNo, key, "missing value")
	}

	if strings.HasPrefix(valRaw, "[") {
		if depth, closed := scanBracketDepth(valRaw, 0); !closed {
			var mErr error
			valRaw, mErr = p.collectMultilineArray(lineNo, key, valRaw, depth)
			if mErr != nil {
				return mErr
			}
		}
	}

	if _, dup := p.curTbl.entries[key]; dup {
		return syntaxErr(p.doc.source, lineNo, "", fmt.Sprintf("duplicate key %q", key))
	}
	if scope, conflict := p.hasSubtableConflict(key); conflict {
		return syntaxErr(p.doc.source, lineNo, key, fmt.Sprintf("key %q conflicts with table [%s]", scope, scope))
	}

	ent, vErr := parseValue(lineNo, valRaw)
	if vErr != nil {
		return syntaxErr(p.doc.source, lineNo, key, vErr.Error())
	}
	p.curTbl.entries[key] = ent
	return nil
}

func (p *parser) collectMultilineArray(startLine int, key, initial string, depth int) (string, error) {
	var buf strings.Builder
	buf.WriteString(initial)
	for {
		rawLine, hasLF, ok := p.sc.next()
		if !ok {
			return "", syntaxErr(p.doc.source, startLine, key, "unclosed array")
		}
		cleaned, cErr := stripComment(rawLine, hasLF)
		if cErr != nil {
			return "", syntaxErr(p.doc.source, p.sc.lineNo, "", cErr.Error())
		}
		next := trimWS(cleaned)
		if next == "" {
			continue
		}
		buf.WriteByte(' ')
		buf.WriteString(next)
		var closed bool
		depth, closed = scanBracketDepth(next, depth)
		if closed {
			return buf.String(), nil
		}
	}
}

func parseTableHeader(line string) (string, error) {
	if strings.HasPrefix(line, "[[") || !strings.HasSuffix(line, "]") {
		return "", fmt.Errorf("invalid or unsupported table header %q", line)
	}
	inner := trimWS(line[1 : len(line)-1])
	if inner == "" {
		return "", errors.New("empty table header")
	}
	hasWS := strings.ContainsAny(inner, " \t")
	var buf strings.Builder
	if hasWS {
		buf.Grow(len(inner))
	}
	for rest := inner; ; {
		rawSeg, after, more := strings.Cut(rest, ".")
		seg := trimWS(rawSeg)
		if !isValidBareKey(seg) {
			return "", fmt.Errorf("invalid table segment %q in %q", seg, line)
		}
		if hasWS {
			if buf.Len() > 0 {
				buf.WriteByte('.')
			}
			buf.WriteString(seg)
		}
		if !more {
			break
		}
		rest = after
	}
	if hasWS {
		return buf.String(), nil
	}
	return inner, nil
}

func parseValue(line int, raw string) (*entry, error) {
	switch raw[0] {
	case 't', 'f':
		if raw == "true" || raw == "false" {
			return &entry{line: line, kind: kindBool, boolVal: raw == "true"}, nil
		}
	case '[':
		if raw[len(raw)-1] == ']' {
			items, err := parseStringArray(raw[1 : len(raw)-1])
			if err != nil {
				return nil, err
			}
			return &entry{line: line, kind: kindStrSlice, sliceVal: items}, nil
		}
	case '"', '\'':
		if len(raw) >= 2 && raw[len(raw)-1] == raw[0] {
			str, err := parseQuoted(raw)
			if err != nil {
				return nil, err
			}
			return &entry{line: line, kind: kindStr, strVal: str}, nil
		}
	default:
		if n, ok := parseIntValue(raw); ok {
			return &entry{line: line, kind: kindInt, intVal: n}, nil
		}
	}
	return nil, fmt.Errorf("unsupported TOML literal %s", raw)
}

func parseIntValue(raw string) (int64, bool) {
	digits := raw
	if raw[0] == '+' || raw[0] == '-' {
		digits = raw[1:]
	}
	if len(digits) == 0 || !isDigit(digits[0]) || (len(digits) > 1 && digits[0] == '0') {
		return 0, false
	}
	if strings.IndexByte(raw, '_') < 0 {
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil
	}
	return parseUnderscoredInt(raw)
}

func parseUnderscoredInt(raw string) (int64, bool) {
	var buf [38]byte
	if len(raw) > len(buf) {
		return 0, false
	}
	n := 0
	for i := range len(raw) {
		if raw[i] == '_' {
			if i == len(raw)-1 || !isDigit(raw[i-1]) || !isDigit(raw[i+1]) {
				return 0, false
			}
			continue
		}
		buf[n] = raw[i]
		n++
	}
	v, err := strconv.ParseInt(string(buf[:n]), 10, 64)
	return v, err == nil
}

func parseQuoted(raw string) (string, error) {
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		inner := raw[1 : len(raw)-1]
		if strings.Contains(inner, "'") {
			return "", fmt.Errorf("unexpected quote inside literal string %s", raw)
		}
		return inner, nil
	}
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("expected quoted string, got %s", raw)
	}
	return unquoteBasic(raw)
}

func unquoteBasic(raw string) (string, error) {
	inner := raw[1 : len(raw)-1]
	if strings.IndexByte(inner, '\\') < 0 {
		if strings.IndexByte(inner, '"') >= 0 {
			return "", fmt.Errorf("unexpected quote inside basic string %s", raw)
		}
		return inner, nil
	}
	var buf strings.Builder
	buf.Grow(len(inner))
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if ch == '"' {
			return "", fmt.Errorf("unexpected quote inside basic string %s", raw)
		}
		if ch != '\\' {
			buf.WriteByte(ch)
			continue
		}
		r, advance, err := parseEscape(raw, inner, i+1)
		if err != nil {
			return "", err
		}
		buf.WriteRune(r)
		i += advance
	}
	return buf.String(), nil
}

func parseEscape(raw, inner string, escIdx int) (rune, int, error) {
	if escIdx >= len(inner) {
		return 0, 0, fmt.Errorf("incomplete escape sequence in %s", raw)
	}
	esc := inner[escIdx]
	if mapped, ok := shortEscape(esc); ok {
		return mapped, 1, nil
	}
	if esc != 'u' && esc != 'U' {
		return 0, 0, fmt.Errorf("invalid escape sequence \\%c", esc)
	}
	width := 4
	if esc == 'U' {
		width = 8
	}
	if len(inner)-escIdx-1 < width {
		return 0, 0, fmt.Errorf("incomplete unicode escape in %s", raw)
	}
	hex := inner[escIdx+1 : escIdx+1+width]
	// 21 bits covers [0, 0x1FFFFF], bounding rune(v) safely within int32.
	v, err := strconv.ParseUint(hex, 16, 21)
	if err != nil || !utf8.ValidRune(rune(v)) {
		return 0, 0, fmt.Errorf("invalid unicode escape \\%c%s", esc, hex)
	}
	return rune(v), 1 + width, nil
}

func shortEscape(esc byte) (rune, bool) {
	switch esc {
	case 'b':
		return '\b', true
	case 't':
		return '\t', true
	case 'n':
		return '\n', true
	case 'f':
		return '\f', true
	case 'r':
		return '\r', true
	case '"':
		return '"', true
	case '\\':
		return '\\', true
	default:
		return 0, false
	}
}

func parseStringArray(inner string) ([]string, error) {
	inner = trimWS(inner)
	if inner == "" {
		return []string{}, nil
	}
	items := make([]string, 0, min(strings.Count(inner, ",")+1, 64))
	var q quoteState
	start := 0

	addElem := func(tok string) error {
		s, err := parseQuoted(tok)
		if err != nil {
			return fmt.Errorf("array element %s must be quoted string: %w", tok, err)
		}
		items = append(items, s)
		return nil
	}

	for i := range len(inner) {
		if !q.step(inner[i]) && inner[i] == ',' {
			tok := trimWS(inner[start:i])
			if tok == "" {
				return nil, errors.New("unexpected comma in array")
			}
			if err := addElem(tok); err != nil {
				return nil, err
			}
			start = i + 1
		}
	}
	if tok := trimWS(inner[start:]); tok != "" {
		if err := addElem(tok); err != nil {
			return nil, err
		}
	}
	return items, nil
}

type quoteState struct {
	inDouble bool
	inSingle bool
	escaped  bool
}

// step advances quote tracking for ch and reports whether ch lies inside a
// quoted literal (including its closing quote, excluding its opening quote).
func (q *quoteState) step(ch byte) bool {
	if q.escaped {
		q.escaped = false
		return true
	}
	if q.inDouble {
		switch ch {
		case '\\':
			q.escaped = true
		case '"':
			q.inDouble = false
		}
		return true
	}
	if q.inSingle {
		if ch == '\'' {
			q.inSingle = false
		}
		return true
	}
	switch ch {
	case '"':
		q.inDouble = true
	case '\'':
		q.inSingle = true
	}
	return false
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isControlByte(ch byte) bool {
	return (ch < 0x20 && ch != '\t') || ch == 0x7f
}

func trimWS(s string) string {
	return strings.Trim(s, " \t")
}

func isValidBareKey(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		ch := s[i]
		ok := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			isDigit(ch) ||
			ch == '_' || ch == '-'
		if !ok {
			return false
		}
	}
	return true
}

func scanBracketDepth(s string, depth int) (int, bool) {
	var q quoteState
	for i := range len(s) {
		if q.step(s[i]) {
			continue
		}
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return 0, true
			}
		}
	}
	return depth, false
}

func stripComment(rawLine string, hasLF bool) (string, error) {
	if hasLF {
		rawLine = strings.TrimSuffix(rawLine, "\r")
	}
	var q quoteState
	commentAt := len(rawLine)
	for i := range len(rawLine) {
		ch := rawLine[i]
		if isControlByte(ch) {
			return "", fmt.Errorf("invalid control character 0x%02x", ch)
		}
		if commentAt == len(rawLine) && !q.step(ch) && ch == '#' {
			commentAt = i
		}
	}
	if q.inDouble || q.inSingle {
		return "", errors.New("unterminated quoted string")
	}
	return rawLine[:commentAt], nil
}
