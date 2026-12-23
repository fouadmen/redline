package diagram

import (
	"fmt"
	"strings"
)

func shapeOf(name string) (shape, bool) {
	switch name {
	case "rect", "proc", "process", "rectangle", "squareRect", "note", "odd", "rect_left_inv_arrow",
		"lean-r", "lean-right", "in-out", "lean_right", "lean-l", "lean-left", "out-in", "lean_left",
		"trap-b", "priority", "trapezoid-bottom", "trapezoid", "trap-t", "manual", "trapezoid-top", "inv-trapezoid", "inv_trapezoid",
		"notch-rect", "card", "notched-rectangle", "delay", "half-rounded-rectangle", "doc", "document", "lin-doc", "lined-document",
		"docs", "documents", "st-doc", "stacked-document", "st-rect", "procs", "processes", "stacked-rectangle",
		"curv-trap", "curved-trapezoid", "display", "div-rect", "div-proc", "divided-rectangle", "divided-process",
		"tri", "extract", "triangle", "flip-tri", "manual-file", "flipped-triangle", "sl-rect", "manual-input", "sloped-rectangle",
		"win-pane", "internal-storage", "window-pane", "notch-pent", "loop-limit", "notched-pentagon",
		"bow-rect", "stored-data", "bow-tie-rectangle", "tag-doc", "tagged-document",
		"tag-rect", "tagged-rectangle", "tag-proc", "tagged-process",
		"flag", "paper-tape", "hourglass", "collate", "bolt", "com-link", "lightning-bolt", "folder", "directory",
		"bucket", "console", "browser", "person", "composite", "rectWithTitle", "labelRect", "block_arrow", "collapsedGroup",
		"iconSquare", "icon", "imageSquare", "kanbanItem", "defaultMindmapNode", "classBox", "erBox", "requirementBox",
		"usecaseActor", "usecaseActorHollow", "usecaseActorAwesome", "usecaseActorIcon", "usecaseBusiness", "usecaseJsonTable",
		"bpmn-activity", "bpmn-data", "bpmn-data-store", "bpmn-annotation":
		return square, true
	case "rounded", "event", "roundedRect", "state", "iconRounded", "cloud", "bang":
		return round, true
	case "stadium", "terminal", "pill", "circle", "circ", "cross-circ", "summary", "crossed-circle",
		"iconCircle", "mindmapCircle", "usecaseEllipse", "bpmn-start", "bpmn-intermediate", "bpmn-boundary", "bpmn-end":
		return circle, true
	case "fr-rect", "subprocess", "subproc", "framed-rectangle", "subroutine", "lin-rect", "lined-rectangle",
		"lined-process", "lin-proc", "shaded-process", "dbl-circ", "double-circle", "doublecircle":
		return double, true
	case "diam", "decision", "diamond", "question", "hex", "hexagon", "prepare", "choice", "bpmn-gateway":
		return diamond, true
	case "cyl", "db", "database", "cylinder", "lin-cyl", "disk", "lined-cylinder", "h-cyl", "das", "horizontal-cylinder":
		return store, true
	case "brace", "comment", "brace-l", "brace-r", "braces":
		return note, true
	case "text", "anchor":
		return borderless, true
	case "datastore", "data-store":
		return openSided, true
	case "sm-circ", "start", "small-circle", "stateStart", "f-circ", "junction", "filled-circle":
		return start, true
	case "fr-circ", "stop", "framed-circle", "stateEnd":
		return end, true
	case "fork", "join", "forkJoin":
		return forkShape, true
	}
	return square, false
}

const dataField = `(\w+)\s*:\s*("[^"]*"|'[^']*'|[^,}]+)`

const forkLine = "━━━━━━━━━"

func (f *flow) attributes(n *node, s string) error {
	icon, named, shaped := "", false, false
	for _, m := range compiledOnFirstUse(dataField).FindAllStringSubmatch(s, -1) {
		v := strings.TrimSpace(m[2])
		if len(v) > 1 && v[0] == '\'' && v[len(v)-1] == '\'' {
			v = v[1 : len(v)-1]
		}
		switch v = label(v); m[1] {
		case "label":
			n.label, named = v, true
		case "shape":
			sh, ok := shapeOf(v)
			if !ok {
				return fmt.Errorf("there is no shape called %q", v)
			}
			n.shape, shaped = sh, true
		case "icon":
			icon = v[strings.LastIndexByte(v, ':')+1:]
		case "img":
			icon = "image"
		case "form":
			switch {
			case shaped:
			case v == "circle":
				n.shape = circle
			case v == "rounded":
				n.shape = round
			}
		}
	}
	switch unlabelled := !named && n.label == n.id; {
	case unlabelled && icon != "":
		n.label = icon
	case n.shape == forkShape:
		n.shape = square
		if unlabelled {
			n.label = forkLine
		}
	case (n.shape == start || n.shape == end) && !unlabelled:
		n.shape = circle
	}
	return nil
}
