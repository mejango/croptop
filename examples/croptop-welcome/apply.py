"""Write the built posts into a Croptop data folder's copy of croptop.eth: python3 apply.py <data-dir>"""
import json,re,shutil,sys,time
from pathlib import Path
root=Path(__file__).parent
articles=Path(sys.argv[1])/'sites/DFF00C4E-05B8-4DD3-8CF4-95DF628F4C95/Articles'
download=(root/'download/post.md').read_text()
download_files=[root/'download/download.js',*(root/'photo'/name for name in re.findall(r'src="(\w+\.jpg)"',download))]
def save(id,content,files,summary=None):
 path=articles/f'{id}.json';post=json.loads(path.read_text())
 # Only listed attachments are published with the post.
 attached=post.setdefault('attachments',[]);missing=[f.name for f in files if f.name not in attached]
 changed=[f for f in files if not (articles/id/f.name).is_file() or (articles/id/f.name).read_bytes()!=f.read_bytes()]
 if (summary is None or post.get('summary')==summary) and post['content']==content and not missing and not changed:return
 if summary is not None:post['summary']=summary
 post['content']=content;post['modified']=time.time()-978307200;attached+=missing
 post.pop('contentRendered',None)
 for f in changed:
  shutil.copyfile(f,articles/id/f.name)
  (post.get('cids') or {}).pop(f.name,None)
 path.write_text(json.dumps(post,ensure_ascii=False,indent=2));print('updated',post['title'])
manifest=json.loads((root/'manifest.json').read_text())
for p in manifest:
 d=root/'posts'/p['key'];content=(d/'post.html').read_text();files=[d/'post.html',d/'preview.js',d/'source.html',root/'welcome.js',*sorted(d.glob('*.jpg'))]
 if p['key']=='start':
  # Start carries the downloads too; its own Source link already covers them.
  content+='\n\n<div id="get-croptop"></div>\n\n'+download[:download.index('<div class="ct-download-source">')].rstrip();files.extend(download_files)
 summary={'documents':'How Croptop publishes and shares your site.', 'art':'A website inside a post.'}.get(p['key'])
 save(p['id'],content,files,summary)
save('9E6717AF-A8EF-4475-8FC8-CB3BC64E7846',download,[*download_files,root/'download/source.html'])
