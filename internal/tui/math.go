package tui

func (r *renderer) mathSpan(source string, st style) span {
	return span{source, st.in(r.t.num)}
}
