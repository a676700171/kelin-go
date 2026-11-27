package legacy

// CLRIsNotChineseZhCN restores WapTool.isNotChinese, whose name is misleading:
// it accepts only nonempty CLR-lowercased ASCII letters and digits, not every
// non-Chinese string. The original method returns false for null and empty.
func CLRIsNotChineseZhCN(text Text) (bool, error) {
	if len(text) == 0 {
		return false, nil
	}
	lower, err := CLRLowerZhCN(text)
	if err != nil {
		return false, err
	}
	for _, unit := range lower {
		if !(unit >= '0' && unit <= '9' || unit >= 'a' && unit <= 'z') {
			return false, nil
		}
	}
	return true, nil
}
