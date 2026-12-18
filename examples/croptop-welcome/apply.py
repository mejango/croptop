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
def ensure_extensions(p):
 id=p['id']
 path=articles/f'{id}.json'
 if path.exists():return
 deleted=articles.parent/'deleted.json'
 if deleted.exists() and id in json.loads(deleted.read_text()):
  raise ValueError('Extensions was deleted. Restore the post before updating it.')
 def pin(key):
  item=next(m for m in manifest if m['key']==key)
  return json.loads((articles/(item['id']+'.json')).read_text())['pinned']
 (articles/id).mkdir(exist_ok=True)
 now=time.time()-978307200
 post=dict(id=id,title=p['title'],created=now,modified=now,pinned=(pin('art')+pin('bots'))/2,
           articleType=0,link=f'/{id}/',tags={p['tag']:p['tag']},attachments=[],content='')
 path.write_text(json.dumps(post,indent=2))
for p in manifest:
 if p['key']=='extensions':ensure_extensions(p)
 d=root/'posts'/p['key'];content=(d/'post.html').read_text();files=[d/'post.html',d/'preview.js',d/'source.html',root/'welcome.js',*sorted(d.glob('*.jpg'))]
 if p['key'] in ('bots','extensions'):
  files.extend(root.parent/'extensions'/name for name in ('README.md','announcement.json','comments.json','preferences.json'))
 if p['key']=='start':
  # Start carries the downloads too; its own Source link already covers them.
  content+='\n\n<div id="get-croptop"></div>\n\n'+download[:download.index('<div class="ct-download-source">')].rstrip();files.extend(download_files)
 summary={'extensions':'Try announcements and comments, then build your own website extension.', 'bots':'Copy a prompt for your assistant to get started with Croptop.', 'documents':'How Croptop publishes and shares your site.', 'art':'A website inside a post.'}.get(p['key'])
 save(p['id'],content,files,summary)
save('9E6717AF-A8EF-4475-8FC8-CB3BC64E7846',download,[*download_files,root/'download/source.html'])
