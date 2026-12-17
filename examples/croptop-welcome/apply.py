"""Write the built posts into a Croptop data folder's copy of croptop.eth: python3 apply.py <data-dir>"""
import json,re,shutil,sys,time
from pathlib import Path
root=Path(__file__).parent
articles=Path(sys.argv[1])/'sites/DFF00C4E-05B8-4DD3-8CF4-95DF628F4C95/Articles'
download=(root/'download/post.md').read_text()
download_files=[root/'download/download.js',*(root/'photo'/name for name in re.findall(r'src="(\w+\.jpg)"',download))]
def save(id,content,files):
 path=articles/f'{id}.json';post=json.loads(path.read_text())
 # Only listed attachments are published with the post.
 attached=post.setdefault('attachments',[]);missing=[f.name for f in files if f.name not in attached]
 if post['content']==content and not missing:return
 post['content']=content;post['modified']=time.time()-978307200;attached+=missing
 post.pop('contentRendered',None)
 for f in files:shutil.copyfile(f,articles/id/f.name)
 path.write_text(json.dumps(post,ensure_ascii=False,indent=2));print('updated',post['title'])
manifest=json.loads((root/'manifest.json').read_text())
for p in manifest:
 d=root/'posts'/p['key'];content=(d/'post.html').read_text();files=[d/'post.html',d/'preview.js',d/'source.html',root/'welcome.js',*sorted(d.glob('*.jpg'))]
 if p['key']=='start':
  # Start carries the downloads too; its own Source link already covers them.
  content+='\n\n<div id="get-croptop"></div>\n\n'+download[:download.index('<div class="ct-download-source">')].rstrip();files.extend(download_files)
 save(p['id'],content,files)
# The feed lists pinned posts newest pin first: hand the posts' own pin times out in manifest order.
pins=sorted((json.loads((articles/f"{p['id']}.json").read_text())['pinned'] for p in manifest),reverse=True)
for p,pin in zip(manifest,pins):
 path=articles/f"{p['id']}.json";post=json.loads(path.read_text())
 if post['pinned']!=pin:post['pinned']=pin;path.write_text(json.dumps(post,ensure_ascii=False,indent=2));print('moved',post['title'])
save('9E6717AF-A8EF-4475-8FC8-CB3BC64E7846',download,[*download_files,root/'download/source.html'])
# Keep the existing wallet module and its mounted form across feed modal visits.
allowances='2FA8D315-0C3D-45E3-BE7C-614D0F237773'
card='<script type="croptop/preview">\n'+(root/'allowances-preview.js').read_text()+'\n</script>'
content=json.loads((articles/f'{allowances}.json').read_text())['content']
content,n=re.subn(r'<script type="croptop/preview">.*?</script>',lambda _:card,content,flags=re.S)
assert n==1
# The module executes once per page. The classic script runs on every open.
mount='<div id="ct-category-manager"></div>'
reuse="""<script>
(() => {
  const form = document.currentScript.previousElementSibling;
  if (document.croptopAllowances) form.replaceWith(document.croptopAllowances);
  else document.croptopAllowances = form;
})();
</script>"""
if reuse not in content:
 assert content.count(mount)==1
 content=content.replace(mount,mount+'\n'+reuse)
save(allowances,content,[])
# Links and buttons on the cream page: the same pink as jango.eth.
settings=articles.parent/'templateSettings.json'
s=json.loads(settings.read_text());s['highlightColor']='#F056C1';settings.write_text(json.dumps(s,indent=2,sort_keys=True))
