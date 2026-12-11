package css

import "testing"

func TestSizeContainment(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		tag        string
		wantInline bool
		wantBlock  bool
	}{
		{
			name:       "plain div",
			src:        `<style>div { color: black; }</style><div></div>`,
			tag:        "div",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "block div without container-type",
			src:        `<style>div { display: block; }</style><div></div>`,
			tag:        "div",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "inline-size div",
			src:        `<style>div { container-type: inline-size; }</style><div></div>`,
			tag:        "div",
			wantInline: true,
			wantBlock:  false,
		},
		{
			name:       "size div",
			src:        `<style>div { container-type: size; }</style><div></div>`,
			tag:        "div",
			wantInline: true,
			wantBlock:  true,
		},
		{
			name:       "table div",
			src:        `<style>div { display: table; container-type: size; }</style><div></div>`,
			tag:        "div",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "ruby div",
			src:        `<style>div { display: ruby; container-type: size; }</style><div></div>`,
			tag:        "div",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "in-flow inline span",
			src:        `<style>span { container-type: size; }</style><span></span>`,
			tag:        "span",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "floated span",
			src:        `<style>span { float: left; container-type: size; }</style><span></span>`,
			tag:        "span",
			wantInline: true,
			wantBlock:  true,
		},
		{
			name:       "img",
			src:        `<style>img { container-type: size; }</style><img>`,
			tag:        "img",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "iframe",
			src:        `<style>iframe { container-type: size; }</style><iframe></iframe>`,
			tag:        "iframe",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "video",
			src:        `<style>video { container-type: size; }</style><video></video>`,
			tag:        "video",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "object",
			src:        `<style>object { container-type: size; }</style><object></object>`,
			tag:        "object",
			wantInline: false,
			wantBlock:  false,
		},
		{
			name:       "embed",
			src:        `<style>embed { container-type: size; }</style><embed>`,
			tag:        "embed",
			wantInline: false,
			wantBlock:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, c := cqCompute(t, tt.src)
			node := find(doc.Body, tt.tag)
			style := c.Style(node)
			inline, block := c.SizeContainment(node, style)
			if inline != tt.wantInline || block != tt.wantBlock {
				t.Errorf("%s: SizeContainment() = (%t, %t), want (%t, %t)",
					tt.name, inline, block, tt.wantInline, tt.wantBlock)
			}
			if got := c.ContainerEligible(node, style); got != tt.wantInline {
				t.Errorf("%s: ContainerEligible() = %t, want %t",
					tt.name, got, tt.wantInline)
			}
		})
	}

	_, c := cqCompute(t, `<style></style>`)
	inline, block := c.SizeContainment(nil, nil)
	if inline || block {
		t.Errorf("nil node/style: SizeContainment() = (%t, %t), want (false, false)", inline, block)
	}
}

func TestSizeContainmentNilComputed(t *testing.T) {
	doc, computed := cqCompute(t, `<style>span { container-type: size; }</style><span></span>`)
	node := find(doc.Body, "span")
	style := computed.Style(node)

	// An in-flow inline span needs its parent's display, which is false for a nil receiver.
	var c *Computed
	inline, block := c.SizeContainment(node, style)
	if inline || block {
		t.Errorf("nil Computed: SizeContainment() = (%t, %t), want (false, false)", inline, block)
	}
	if got := c.ContainerEligible(node, style); got {
		t.Errorf("nil Computed: ContainerEligible() = %t, want false", got)
	}
}
