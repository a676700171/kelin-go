package render

import "kelin-go/internal/legacy"

// CLR string/Int32.Parse overloads, exception inheritance and StringWriter
// objects are explicit host operations; no Framework4/HTML5 substitution.
type LinkDesktopHtmlDecodeSteps struct {
	StringIndexOfChar   func(value legacy.Text, ch uint16) (int32, error)
	StringIndexOfAny    func(value legacy.Text, characters any, start int32) (int32, error)
	StringLength        func(value legacy.Text) (int32, error)
	StringChar          func(value legacy.Text, index int32) (uint16, error)
	StringSubstring     func(value legacy.Text, start, count int32) (legacy.Text, error)
	StringSubstringFrom func(value legacy.Text, start int32) (legacy.Text, error)
	EndingCharacters    func() (any, error)
	// nil styles means Parse(string); 512 means Parse(string, AllowHexSpecifier).
	ParseInt32       func(value legacy.Text, styles *int32) (int32, error)
	ExceptionMatches func(err error, clrType string) (bool, error)
	EntityLookup     func(name legacy.Text) (uint16, error)
	NewStringBuilder func() (any, error)
	NewStringWriter  func(builder any) (any, error)
	BuilderToString  func(builder any) (legacy.Text, error)
	WriteText        func(writer any, value legacy.Text) error
	WriteChar        func(writer any, ch uint16) error
}

// All static fields belong to one real HtmlEntities type owner. Array objects,
// lock identity, typed Char boxes, Hashtable semantics and cctor caching stay host.
type LinkDesktopHtmlDecodeEntitySteps struct {
	TableField          func() (any, error)
	StoreTable          func(table any) error
	LockField           func() (any, error)
	MonitorEnter        func(lock any) error
	MonitorExit         func(lock any) error
	NewHashtable        func() (any, error)
	EntitiesList        func() (any, error)
	ArrayLength         func(array any) (int32, error)
	StringElement       func(array any, index int32) (legacy.Text, error)
	StringSubstringFrom func(value legacy.Text, start int32) (legacy.Text, error)
	StringChar          func(value legacy.Text, index int32) (uint16, error)
	BoxChar             func(ch uint16) (any, error)
	HashtableSet        func(table any, key legacy.Text, value any) error
	HashtableGet        func(table any, key legacy.Text) (any, error)
	UnboxChar           func(value any) (uint16, error)
	NewObject           func() (any, error)
	StoreLock           func(lock any) error
	NewStringArray      func(length int32) (any, error)
	// The host resolves/interns the exact original ldstr, using the descriptors.
	EntityLiteral     func(index int32) (legacy.Text, error)
	SetStringElement  func(array any, index int32, value legacy.Text) error
	StoreEntitiesList func(array any) error
}

type LinkDesktopHtmlDecodeEndingCharacterSteps struct {
	NewCharArray          func(length int32) (any, error)
	SetCharElement        func(array any, index int32, ch uint16) error
	StoreEndingCharacters func(array any) error
}

func linkDesktopHtmlDecodePending(stage string) error {
	return linkDesktopStandardControlPending("CLR2 HtmlDecode " + stage)
}
func (p LinkDesktopHtmlDecodeSteps) index(value legacy.Text) (int32, error) {
	if p.StringIndexOfChar == nil {
		return 0, linkDesktopHtmlDecodePending("String.IndexOf(Char)")
	}
	return p.StringIndexOfChar(value, '&')
}
func (p LinkDesktopHtmlDecodeSteps) length(value legacy.Text) (int32, error) {
	if p.StringLength == nil {
		return 0, linkDesktopHtmlDecodePending("String.get_Length")
	}
	return p.StringLength(value)
}
func (p LinkDesktopHtmlDecodeSteps) char(value legacy.Text, index int32) (uint16, error) {
	if p.StringChar == nil {
		return 0, linkDesktopHtmlDecodePending("String.get_Chars")
	}
	return p.StringChar(value, index)
}
func (p LinkDesktopHtmlDecodeSteps) text(writer any, value legacy.Text) error {
	if p.WriteText == nil {
		return linkDesktopHtmlDecodePending("TextWriter.Write(string)")
	}
	return p.WriteText(writer, value)
}
func (p LinkDesktopHtmlDecodeSteps) writeChar(writer any, value uint16) error {
	if p.WriteChar == nil {
		return linkDesktopHtmlDecodePending("TextWriter.Write(char)")
	}
	return p.WriteChar(writer, value)
}

// String overload RVA131664/45 bytes: null/no-& returns the original string.
// Otherwise StringBuilder -> StringWriter -> writer overload -> builder.ToString;
// there is no Dispose/finally or capacity-based replacement allocation.
func DecodeLinkDesktopHtml(p LinkDesktopHtmlDecodeSteps, value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	index, err := p.index(value)
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return value, nil
	}
	if p.NewStringBuilder == nil {
		return nil, linkDesktopHtmlDecodePending("new StringBuilder()")
	}
	builder, err := p.NewStringBuilder()
	if err != nil {
		return nil, err
	}
	if p.NewStringWriter == nil {
		return nil, linkDesktopHtmlDecodePending("new StringWriter(StringBuilder)")
	}
	writer, err := p.NewStringWriter(builder)
	if err != nil {
		return nil, err
	}
	if err := DecodeLinkDesktopHtmlTo(p, value, writer); err != nil {
		return nil, err
	}
	if p.BuilderToString == nil {
		return nil, linkDesktopHtmlDecodePending("virtual builder.ToString")
	}
	return p.BuilderToString(builder)
}

// The complete original try block starts at entity[1], including both substring
// calls and Parse. Decimal uses the current-culture default Parse(string).
func (p LinkDesktopHtmlDecodeSteps) numeric(entity legacy.Text) (uint16, error) {
	ch, err := p.char(entity, 1)
	if err != nil {
		return 0, err
	}
	hex := ch == 'x'
	if !hex {
		ch, err = p.char(entity, 1)
		if err != nil {
			return 0, err
		}
		hex = ch == 'X'
	}
	if p.StringSubstringFrom == nil {
		return 0, linkDesktopHtmlDecodePending("String.Substring(start)")
	}
	start := int32(1)
	var styles *int32
	if hex {
		start = 2
		style := int32(512)
		styles = &style
	}
	number, err := p.StringSubstringFrom(entity, start)
	if err != nil {
		return 0, err
	}
	if p.ParseInt32 == nil {
		return 0, linkDesktopHtmlDecodePending("Int32.Parse original overload")
	}
	integer, err := p.ParseInt32(number, styles)
	if err != nil {
		return 0, err
	}
	return uint16(integer), nil
}
func (p LinkDesktopHtmlDecodeSteps) numericCaught(err error) (bool, error) {
	if p.ExceptionMatches == nil {
		return false, linkDesktopHtmlDecodePending("CLR catch type matching")
	}
	matched, matchErr := p.ExceptionMatches(err, "System.FormatException")
	if matchErr != nil || matched {
		return matched, matchErr
	}
	return p.ExceptionMatches(err, "System.ArgumentException")
}

// Writer overload RVA131724/271 bytes. Only FormatException/ArgumentException
// in numeric processing are caught. A caught failure increments i once BEFORE
// writing '&', causing '#' to be skipped. Overflow propagates with prior output.
func DecodeLinkDesktopHtmlTo(p LinkDesktopHtmlDecodeSteps, value legacy.Text, writer any) error {
	if value == nil {
		return nil
	}
	index, err := p.index(value)
	if err != nil {
		return err
	}
	if index < 0 {
		return p.text(writer, value)
	}
	length, err := p.length(value)
	if err != nil {
		return err
	}
	for i := int32(0); i < length; i++ {
		ch, err := p.char(value, i)
		if err != nil {
			return err
		}
		if ch == '&' {
			if p.EndingCharacters == nil {
				return linkDesktopHtmlDecodePending("ldsfld s_entityEndingChars")
			}
			ending, err := p.EndingCharacters()
			if err != nil {
				return err
			}
			if p.StringIndexOfAny == nil {
				return linkDesktopHtmlDecodePending("String.IndexOfAny(chars,start)")
			}
			end, err := p.StringIndexOfAny(value, ending, i+1)
			if err != nil {
				return err
			}
			if end > 0 {
				terminator, err := p.char(value, end)
				if err != nil {
					return err
				}
				if terminator == ';' {
					if p.StringSubstring == nil {
						return linkDesktopHtmlDecodePending("String.Substring(start,count)")
					}
					entity, err := p.StringSubstring(value, i+1, end-i-1)
					if err != nil {
						return err
					}
					entityLength, err := p.length(entity)
					if err != nil {
						return err
					}
					numeric := false
					if entityLength > 1 {
						first, err := p.char(entity, 0)
						if err != nil {
							return err
						}
						numeric = first == '#'
					}
					if numeric {
						decoded, err := p.numeric(entity)
						if err != nil {
							caught, matchErr := p.numericCaught(err)
							if matchErr != nil {
								return matchErr
							}
							if !caught {
								return err
							}
							i++
						} else {
							ch = decoded
							i = end
						}
					} else {
						i = end
						if p.EntityLookup == nil {
							return linkDesktopHtmlDecodePending("HtmlEntities.Lookup")
						}
						decoded, err := p.EntityLookup(entity)
						if err != nil {
							return err
						}
						if decoded != 0 {
							ch = decoded
						} else {
							if err := p.writeChar(writer, '&'); err != nil {
								return err
							}
							if err := p.text(writer, entity); err != nil {
								return err
							}
							if err := p.writeChar(writer, ';'); err != nil {
								return err
							}
							continue
						}
					}
				}
			}
		}
		if err := p.writeChar(writer, ch); err != nil {
			return err
		}
	}
	return nil
}

// The lock is captured once. Enter is OUTSIDE try/finally; Exit overrides any
// earlier exception. A cache hit inside the lock still runs Exit.
func (p LinkDesktopHtmlDecodeEntitySteps) initializeLookupLocked() (err error) {
	if p.LockField == nil {
		return linkDesktopHtmlDecodePending("ldsfld _lookupLockObject")
	}
	lock, err := p.LockField()
	if err != nil {
		return err
	}
	if p.MonitorEnter == nil {
		return linkDesktopHtmlDecodePending("Monitor.Enter")
	}
	if err := p.MonitorEnter(lock); err != nil {
		return err
	}
	defer func() {
		if p.MonitorExit == nil {
			err = linkDesktopHtmlDecodePending("Monitor.Exit")
			return
		}
		if exitErr := p.MonitorExit(lock); exitErr != nil {
			err = exitErr
		}
	}()
	table, err := p.TableField()
	if err != nil {
		return err
	}
	if table != nil {
		return nil
	}
	if p.NewHashtable == nil {
		return linkDesktopHtmlDecodePending("new Hashtable()")
	}
	table, err = p.NewHashtable()
	if err != nil {
		return err
	}
	if p.EntitiesList == nil {
		return linkDesktopHtmlDecodePending("ldsfld _entitiesList")
	}
	array, err := p.EntitiesList()
	if err != nil {
		return err
	}
	for i := int32(0); ; i++ {
		if p.ArrayLength == nil {
			return linkDesktopHtmlDecodePending("ldlen String[]")
		}
		length, err := p.ArrayLength(array)
		if err != nil {
			return err
		}
		if i >= length {
			break
		}
		if p.StringElement == nil {
			return linkDesktopHtmlDecodePending("ldelem.ref String[]")
		}
		literal, err := p.StringElement(array, i)
		if err != nil {
			return err
		}
		if p.StringSubstringFrom == nil {
			return linkDesktopHtmlDecodePending("entity.Substring(2)")
		}
		key, err := p.StringSubstringFrom(literal, 2)
		if err != nil {
			return err
		}
		if p.StringChar == nil {
			return linkDesktopHtmlDecodePending("entity.get_Chars(0)")
		}
		ch, err := p.StringChar(literal, 0)
		if err != nil {
			return err
		}
		if p.BoxChar == nil {
			return linkDesktopHtmlDecodePending("box Char")
		}
		box, err := p.BoxChar(ch)
		if err != nil {
			return err
		}
		if p.HashtableSet == nil {
			return linkDesktopHtmlDecodePending("Hashtable.set_Item")
		}
		if err := p.HashtableSet(table, key, box); err != nil {
			return err
		}
	}
	if p.StoreTable == nil {
		return linkDesktopHtmlDecodePending("stsfld _entitiesLookupTable")
	}
	return p.StoreTable(table)
}

// HtmlEntities.Lookup RVA137200/128 bytes: publication only after the complete
// local table fill, then fresh static field for get_Item and exact unbox Char.
func LookupLinkDesktopHtmlEntity(p LinkDesktopHtmlDecodeEntitySteps, name legacy.Text) (uint16, error) {
	if p.TableField == nil {
		return 0, linkDesktopHtmlDecodePending("ldsfld _entitiesLookupTable")
	}
	table, err := p.TableField()
	if err != nil {
		return 0, err
	}
	if table == nil {
		if err := p.initializeLookupLocked(); err != nil {
			return 0, err
		}
	}
	table, err = p.TableField()
	if err != nil {
		return 0, err
	}
	if p.HashtableGet == nil {
		return 0, linkDesktopHtmlDecodePending("Hashtable.get_Item")
	}
	value, err := p.HashtableGet(table, name)
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, nil
	}
	if p.UnboxChar == nil {
		return 0, linkDesktopHtmlDecodePending("unbox.any Char")
	}
	return p.UnboxChar(value)
}

// HttpUtility cctor RVA136872/24 bytes. Type initialization timing/caching is
// the host's responsibility, not a per-decode allocation.
func InitializeLinkDesktopHtmlDecodeEndingCharacters(p LinkDesktopHtmlDecodeEndingCharacterSteps) error {
	if p.NewCharArray == nil {
		return linkDesktopHtmlDecodePending("newarr Char")
	}
	array, err := p.NewCharArray(2)
	if err != nil {
		return err
	}
	if p.SetCharElement == nil {
		return linkDesktopHtmlDecodePending("stelem.i2")
	}
	if err := p.SetCharElement(array, 0, ';'); err != nil {
		return err
	}
	if err := p.SetCharElement(array, 1, '&'); err != nil {
		return err
	}
	if p.StoreEndingCharacters == nil {
		return linkDesktopHtmlDecodePending("stsfld s_entityEndingChars")
	}
	return p.StoreEndingCharacters(array)
}

// HtmlEntities cctor RVA137356/2659 bytes. Preserve lock publication before
// String[252] creation, ordered original literals and final list publication.
func InitializeLinkDesktopHtmlEntities(p LinkDesktopHtmlDecodeEntitySteps) error {
	if p.NewObject == nil {
		return linkDesktopHtmlDecodePending("new Object()")
	}
	lock, err := p.NewObject()
	if err != nil {
		return err
	}
	if p.StoreLock == nil {
		return linkDesktopHtmlDecodePending("stsfld _lookupLockObject")
	}
	if err := p.StoreLock(lock); err != nil {
		return err
	}
	if p.NewStringArray == nil {
		return linkDesktopHtmlDecodePending("newarr String")
	}
	array, err := p.NewStringArray(252)
	if err != nil {
		return err
	}
	for i := int32(0); i < 252; i++ {
		if p.EntityLiteral == nil {
			return linkDesktopHtmlDecodePending("ldstr original entity literal")
		}
		literal, err := p.EntityLiteral(i)
		if err != nil {
			return err
		}
		if p.SetStringElement == nil {
			return linkDesktopHtmlDecodePending("stelem.ref String[]")
		}
		if err := p.SetStringElement(array, i, literal); err != nil {
			return err
		}
	}
	if p.StoreEntitiesList == nil {
		return linkDesktopHtmlDecodePending("stsfld _entitiesList")
	}
	return p.StoreEntitiesList(array)
}

func LinkDesktopHtmlDecodeWithEntities(p LinkDesktopHtmlDecodeSteps, e LinkDesktopHtmlDecodeEntitySteps) LinkDesktopHtmlDecodeSteps {
	p.EntityLookup = func(name legacy.Text) (uint16, error) { return LookupLinkDesktopHtmlEntity(e, name) }
	return p
}
func LinkDesktopHtmlContentDecodeSteps(p LinkDesktopHtmlContentRenderSteps, h LinkDesktopHtmlDecodeSteps) LinkDesktopHtmlContentRenderSteps {
	p.HtmlDecode = func(value legacy.Text) (legacy.Text, error) { return DecodeLinkDesktopHtml(h, value) }
	return p
}

// B's TextWriter sink dispatches the exact virtual overload on the given actual
// StringWriter/HtmlTextWriter owner. Do not replace this with encoded Write.
func LinkDesktopHtmlDecodeTextWriterSteps(p LinkDesktopHtmlDecodeSteps, sink func(any, string, string, ...any) error) LinkDesktopHtmlDecodeSteps {
	p.WriteText = func(writer any, value legacy.Text) error {
		if sink == nil {
			return linkDesktopHtmlDecodePending("TextWriter sink")
		}
		return sink(writer, "Write", "2001010E", value)
	}
	p.WriteChar = func(writer any, value uint16) error {
		if sink == nil {
			return linkDesktopHtmlDecodePending("TextWriter sink")
		}
		return sink(writer, "Write", "20010103", value)
	}
	return p
}

// This is metadata access for the original literal table, NOT target ldstr
// execution or its intern/allocation semantics; the cctor uses EntityLiteral.
func LinkDesktopHtmlDecodeEntityLiteralDescriptor(index int32) (uint16, string, error) {
	if index < 0 || index >= int32(len(linkDesktopHtmlDecodeEntityLiterals)) {
		return 0, "", linkDesktopHtmlDecodePending("entity metadata index")
	}
	literal := linkDesktopHtmlDecodeEntityLiterals[index]
	return literal.ch, literal.name, nil
}

var linkDesktopHtmlDecodeEntityLiterals = [...]struct {
	ch   uint16
	name string
}{
	0:   {0x0022, "quot"},
	1:   {0x0026, "amp"},
	2:   {0x003C, "lt"},
	3:   {0x003E, "gt"},
	4:   {0x00A0, "nbsp"},
	5:   {0x00A1, "iexcl"},
	6:   {0x00A2, "cent"},
	7:   {0x00A3, "pound"},
	8:   {0x00A4, "curren"},
	9:   {0x00A5, "yen"},
	10:  {0x00A6, "brvbar"},
	11:  {0x00A7, "sect"},
	12:  {0x00A8, "uml"},
	13:  {0x00A9, "copy"},
	14:  {0x00AA, "ordf"},
	15:  {0x00AB, "laquo"},
	16:  {0x00AC, "not"},
	17:  {0x00AD, "shy"},
	18:  {0x00AE, "reg"},
	19:  {0x00AF, "macr"},
	20:  {0x00B0, "deg"},
	21:  {0x00B1, "plusmn"},
	22:  {0x00B2, "sup2"},
	23:  {0x00B3, "sup3"},
	24:  {0x00B4, "acute"},
	25:  {0x00B5, "micro"},
	26:  {0x00B6, "para"},
	27:  {0x00B7, "middot"},
	28:  {0x00B8, "cedil"},
	29:  {0x00B9, "sup1"},
	30:  {0x00BA, "ordm"},
	31:  {0x00BB, "raquo"},
	32:  {0x00BC, "frac14"},
	33:  {0x00BD, "frac12"},
	34:  {0x00BE, "frac34"},
	35:  {0x00BF, "iquest"},
	36:  {0x00C0, "Agrave"},
	37:  {0x00C1, "Aacute"},
	38:  {0x00C2, "Acirc"},
	39:  {0x00C3, "Atilde"},
	40:  {0x00C4, "Auml"},
	41:  {0x00C5, "Aring"},
	42:  {0x00C6, "AElig"},
	43:  {0x00C7, "Ccedil"},
	44:  {0x00C8, "Egrave"},
	45:  {0x00C9, "Eacute"},
	46:  {0x00CA, "Ecirc"},
	47:  {0x00CB, "Euml"},
	48:  {0x00CC, "Igrave"},
	49:  {0x00CD, "Iacute"},
	50:  {0x00CE, "Icirc"},
	51:  {0x00CF, "Iuml"},
	52:  {0x00D0, "ETH"},
	53:  {0x00D1, "Ntilde"},
	54:  {0x00D2, "Ograve"},
	55:  {0x00D3, "Oacute"},
	56:  {0x00D4, "Ocirc"},
	57:  {0x00D5, "Otilde"},
	58:  {0x00D6, "Ouml"},
	59:  {0x00D7, "times"},
	60:  {0x00D8, "Oslash"},
	61:  {0x00D9, "Ugrave"},
	62:  {0x00DA, "Uacute"},
	63:  {0x00DB, "Ucirc"},
	64:  {0x00DC, "Uuml"},
	65:  {0x00DD, "Yacute"},
	66:  {0x00DE, "THORN"},
	67:  {0x00DF, "szlig"},
	68:  {0x00E0, "agrave"},
	69:  {0x00E1, "aacute"},
	70:  {0x00E2, "acirc"},
	71:  {0x00E3, "atilde"},
	72:  {0x00E4, "auml"},
	73:  {0x00E5, "aring"},
	74:  {0x00E6, "aelig"},
	75:  {0x00E7, "ccedil"},
	76:  {0x00E8, "egrave"},
	77:  {0x00E9, "eacute"},
	78:  {0x00EA, "ecirc"},
	79:  {0x00EB, "euml"},
	80:  {0x00EC, "igrave"},
	81:  {0x00ED, "iacute"},
	82:  {0x00EE, "icirc"},
	83:  {0x00EF, "iuml"},
	84:  {0x00F0, "eth"},
	85:  {0x00F1, "ntilde"},
	86:  {0x00F2, "ograve"},
	87:  {0x00F3, "oacute"},
	88:  {0x00F4, "ocirc"},
	89:  {0x00F5, "otilde"},
	90:  {0x00F6, "ouml"},
	91:  {0x00F7, "divide"},
	92:  {0x00F8, "oslash"},
	93:  {0x00F9, "ugrave"},
	94:  {0x00FA, "uacute"},
	95:  {0x00FB, "ucirc"},
	96:  {0x00FC, "uuml"},
	97:  {0x00FD, "yacute"},
	98:  {0x00FE, "thorn"},
	99:  {0x00FF, "yuml"},
	100: {0x0152, "OElig"},
	101: {0x0153, "oelig"},
	102: {0x0160, "Scaron"},
	103: {0x0161, "scaron"},
	104: {0x0178, "Yuml"},
	105: {0x0192, "fnof"},
	106: {0x02C6, "circ"},
	107: {0x02DC, "tilde"},
	108: {0x0391, "Alpha"},
	109: {0x0392, "Beta"},
	110: {0x0393, "Gamma"},
	111: {0x0394, "Delta"},
	112: {0x0395, "Epsilon"},
	113: {0x0396, "Zeta"},
	114: {0x0397, "Eta"},
	115: {0x0398, "Theta"},
	116: {0x0399, "Iota"},
	117: {0x039A, "Kappa"},
	118: {0x039B, "Lambda"},
	119: {0x039C, "Mu"},
	120: {0x039D, "Nu"},
	121: {0x039E, "Xi"},
	122: {0x039F, "Omicron"},
	123: {0x03A0, "Pi"},
	124: {0x03A1, "Rho"},
	125: {0x03A3, "Sigma"},
	126: {0x03A4, "Tau"},
	127: {0x03A5, "Upsilon"},
	128: {0x03A6, "Phi"},
	129: {0x03A7, "Chi"},
	130: {0x03A8, "Psi"},
	131: {0x03A9, "Omega"},
	132: {0x03B1, "alpha"},
	133: {0x03B2, "beta"},
	134: {0x03B3, "gamma"},
	135: {0x03B4, "delta"},
	136: {0x03B5, "epsilon"},
	137: {0x03B6, "zeta"},
	138: {0x03B7, "eta"},
	139: {0x03B8, "theta"},
	140: {0x03B9, "iota"},
	141: {0x03BA, "kappa"},
	142: {0x03BB, "lambda"},
	143: {0x03BC, "mu"},
	144: {0x03BD, "nu"},
	145: {0x03BE, "xi"},
	146: {0x03BF, "omicron"},
	147: {0x03C0, "pi"},
	148: {0x03C1, "rho"},
	149: {0x03C2, "sigmaf"},
	150: {0x03C3, "sigma"},
	151: {0x03C4, "tau"},
	152: {0x03C5, "upsilon"},
	153: {0x03C6, "phi"},
	154: {0x03C7, "chi"},
	155: {0x03C8, "psi"},
	156: {0x03C9, "omega"},
	157: {0x03D1, "thetasym"},
	158: {0x03D2, "upsih"},
	159: {0x03D6, "piv"},
	160: {0x2002, "ensp"},
	161: {0x2003, "emsp"},
	162: {0x2009, "thinsp"},
	163: {0x200C, "zwnj"},
	164: {0x200D, "zwj"},
	165: {0x200E, "lrm"},
	166: {0x200F, "rlm"},
	167: {0x2013, "ndash"},
	168: {0x2014, "mdash"},
	169: {0x2018, "lsquo"},
	170: {0x2019, "rsquo"},
	171: {0x201A, "sbquo"},
	172: {0x201C, "ldquo"},
	173: {0x201D, "rdquo"},
	174: {0x201E, "bdquo"},
	175: {0x2020, "dagger"},
	176: {0x2021, "Dagger"},
	177: {0x2022, "bull"},
	178: {0x2026, "hellip"},
	179: {0x2030, "permil"},
	180: {0x2032, "prime"},
	181: {0x2033, "Prime"},
	182: {0x2039, "lsaquo"},
	183: {0x203A, "rsaquo"},
	184: {0x203E, "oline"},
	185: {0x2044, "frasl"},
	186: {0x20AC, "euro"},
	187: {0x2111, "image"},
	188: {0x2118, "weierp"},
	189: {0x211C, "real"},
	190: {0x2122, "trade"},
	191: {0x2135, "alefsym"},
	192: {0x2190, "larr"},
	193: {0x2191, "uarr"},
	194: {0x2192, "rarr"},
	195: {0x2193, "darr"},
	196: {0x2194, "harr"},
	197: {0x21B5, "crarr"},
	198: {0x21D0, "lArr"},
	199: {0x21D1, "uArr"},
	200: {0x21D2, "rArr"},
	201: {0x21D3, "dArr"},
	202: {0x21D4, "hArr"},
	203: {0x2200, "forall"},
	204: {0x2202, "part"},
	205: {0x2203, "exist"},
	206: {0x2205, "empty"},
	207: {0x2207, "nabla"},
	208: {0x2208, "isin"},
	209: {0x2209, "notin"},
	210: {0x220B, "ni"},
	211: {0x220F, "prod"},
	212: {0x2211, "sum"},
	213: {0x2212, "minus"},
	214: {0x2217, "lowast"},
	215: {0x221A, "radic"},
	216: {0x221D, "prop"},
	217: {0x221E, "infin"},
	218: {0x2220, "ang"},
	219: {0x2227, "and"},
	220: {0x2228, "or"},
	221: {0x2229, "cap"},
	222: {0x222A, "cup"},
	223: {0x222B, "int"},
	224: {0x2234, "there4"},
	225: {0x223C, "sim"},
	226: {0x2245, "cong"},
	227: {0x2248, "asymp"},
	228: {0x2260, "ne"},
	229: {0x2261, "equiv"},
	230: {0x2264, "le"},
	231: {0x2265, "ge"},
	232: {0x2282, "sub"},
	233: {0x2283, "sup"},
	234: {0x2284, "nsub"},
	235: {0x2286, "sube"},
	236: {0x2287, "supe"},
	237: {0x2295, "oplus"},
	238: {0x2297, "otimes"},
	239: {0x22A5, "perp"},
	240: {0x22C5, "sdot"},
	241: {0x2308, "lceil"},
	242: {0x2309, "rceil"},
	243: {0x230A, "lfloor"},
	244: {0x230B, "rfloor"},
	245: {0x2329, "lang"},
	246: {0x232A, "rang"},
	247: {0x25CA, "loz"},
	248: {0x2660, "spades"},
	249: {0x2663, "clubs"},
	250: {0x2665, "hearts"},
	251: {0x2666, "diams"},
}
