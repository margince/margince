// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imagenorm

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func styledSVG(css string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><defs><style>` + css +
		`</style></defs><rect class="a" width="10" height="10"/></svg>`)
}

func numbered(n int, format, separator string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf(format, i)
	}
	return strings.Join(parts, separator)
}

func TestDecodeRefusesStyleRulesThatMultiply(t *testing.T) {
	declarations := "{" + strings.Repeat("fill:red;", 60) + "}"
	names := numbered(1000, ".c%d", ",")
	for name, css := range map[string]string{
		"many names with many declarations": names + declarations,
		"the same product over two blocks":  numbered(500, ".c%d", ",") + declarations + "</style><style>" + numbered(500, ".d%d", ",") + declarations,
		"a rule after a rule left open":     "x{<![CDATA[" + names + declarations + "]]>",
		"many names with no declaration":    numbered(maxSVGRuleCells+1, ".c%d", ",") + "{}",
		"many properties on one class":      ".a{" + numbered(maxSVGProperties+1, "p%d:1", ";") + "}",
		"one long value":                    ".a{stroke-dasharray:" + strings.Repeat("1 ", maxSVGRuleValue) + "}",
	} {
		if _, err := Decode(styledSVG(css)); !errors.Is(err, ErrSVGNotDrawable) || !strings.Contains(err.Error(), "style rules") {
			t.Errorf("%s: %v, want the style-rule refusal", name, err)
		}
	}
}

func TestDecodeDrawsAMarkWithADesignToolsStyleBlock(t *testing.T) {
	css := numbered(400, ".cls-%d{fill:#fff;stroke:none;stroke-width:1px;}", "") + ".a,.b{fill:#ff0000;}"
	img, err := Decode(styledSVG(css))
	if err != nil {
		t.Fatalf("an ordinary style block was refused: %v", err)
	}
	if r, g, b, _ := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA(); r>>8 != 0xff || g != 0 || b != 0 {
		t.Errorf("the class painted (%d, %d, %d), want red", r>>8, g>>8, b>>8)
	}
}
