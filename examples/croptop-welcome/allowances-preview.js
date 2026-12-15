// A price tag on a string, in the same flat hand as drawing.js. The label matches the other cards.
export default function (el) {
  const small = el.clientHeight < 140;
  el.innerHTML = `<div style="position:absolute;inset:0;overflow:hidden;background:#fff;color:#0a0a0a">
    <svg viewBox="0 0 200 200" aria-hidden="true" preserveAspectRatio="xMidYMin meet" style="position:absolute;left:0;top:0;width:100%;height:calc(100% - ${small ? 22 : 60}px);overflow:visible">
      <path d="M124 -20C132 10 122 34 101 56" fill="none" stroke="#0a0a0a" stroke-width="6.5" stroke-linecap="round"/>
      <g transform="rotate(14 100 56)">
        <path fill="#0a0a0a" fill-rule="evenodd" d="M84 31C93 26 107 26 116 31C128 42 138 53 146 66C149 98 149 136 146 174C145 181 141 184 134 185C112 187 88 187 66 185C59 184 55 181 54 174C51 136 51 98 54 66C62 53 72 42 84 31ZM100 47A11 10.5 0 1 0 100.1 47Z"/>
        <path d="M121 106C116 96 106 93 97 94C85 95 78 102 80 111C83 125 119 118 121 135C122 146 111 152 100 152C89 152 80 147 77 137M100 83V163" fill="none" stroke="#fff" stroke-width="9" stroke-linecap="round"/>
      </g>
      <path d="M101 56C106 50 111 45 114 38" fill="none" stroke="#0a0a0a" stroke-width="6.5" stroke-linecap="round"/>
    </svg>
    <span style="position:absolute;left:${small ? 10 : 24}px;bottom:${small ? 5 : 22}px;font:700 ${small ? 12 : 17}px/1.6 var(--font-family,system-ui)">Get paid to post</span>
  </div>`;
}
