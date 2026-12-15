"""Write the built posts into a Croptop data folder's copy of croptop.eth: python3 apply.py <data-dir>"""
import json,re,shutil,sys,time
from pathlib import Path
root=Path(__file__).parent
articles=Path(sys.argv[1])/'sites/DFF00C4E-05B8-4DD3-8CF4-95DF628F4C95/Articles'
download=(root/'download/post.md').read_text()
def save(id,content,files):
 path=articles/f'{id}.json';post=json.loads(path.read_text())
 if post['content']==content:return
 post['content']=content;post['modified']=time.time()-978307200
 post.pop('contentRendered',None)
 for f in files:shutil.copyfile(f,articles/id/f.name)
 path.write_text(json.dumps(post,ensure_ascii=False,indent=2));print('updated',post['title'])
for p in json.loads((root/'manifest.json').read_text()):
 d=root/'posts'/p['key'];content=(d/'post.html').read_text();files=[d/'post.html',d/'preview.js',d/'source.html',root/'welcome.js']
 if p['key']=='start':
  # Start carries the downloads too; its own Source link already covers them.
  content+='\n\n<div id="get-croptop"></div>\n\n'+download[:download.index('<div class="ct-download-source">')].rstrip();files.append(root/'download/download.js')
 save(p['id'],content,files)
save('9E6717AF-A8EF-4475-8FC8-CB3BC64E7846',download,[root/'download/download.js',root/'download/source.html'])
# Buying allowances keeps its own widget; only its card changes.
allowances='2FA8D315-0C3D-45E3-BE7C-614D0F237773'
card='<script type="croptop/preview">\n'+(root/'allowances-preview.js').read_text()+'\n</script>'
content=json.loads((articles/f'{allowances}.json').read_text())['content']
content,n=re.subn(r'<script type="croptop/preview">.*?</script>',lambda _:card,content,flags=re.S)
assert n==1
save(allowances,content,[])
# Links and buttons on the cream page: the same pink as jango.eth.
settings=articles.parent/'templateSettings.json'
s=json.loads(settings.read_text());s['highlightColor']='#F056C1';settings.write_text(json.dumps(s,indent=2,sort_keys=True))
# The tag row's edge line shows only while tags run under the view buttons. The template does this
# itself after build 604; until croptop.eth renders with that build, the site carries the same fix.
# ponytail: delete this block, and the code it adds to the site, once that release is installed.
site=articles.parent/'planet.json';s=json.loads(site.read_text())
if 'id="croptop-tag-edge"' not in (s.get('customCodeHead') or ''):
 s['customCodeHead']=(s.get('customCodeHead') or '').rstrip('\n')+"""

<style id="croptop-tag-edge">
#tags-container:not(.clipped) { border-right-color: transparent; }
#tags { width: max-content; }
#tags .tag { margin-bottom: 0; vertical-align: middle; }
</style>
<script>
document.addEventListener('DOMContentLoaded', () => {
  const row = document.getElementById('tags-container');
  if (!row) return;
  const mark = () => row.classList.toggle('clipped', row.scrollLeft + row.clientWidth < row.scrollWidth - 1);
  row.addEventListener('scroll', mark, { passive: true });
  const resize = new ResizeObserver(mark);
  resize.observe(row);
  resize.observe(row.firstElementChild);
});
</script>
"""
 site.write_text(json.dumps(s,ensure_ascii=False,indent=2));print('updated tag row')
