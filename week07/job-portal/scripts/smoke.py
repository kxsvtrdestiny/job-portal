"""Run against a disposable portal. Optional --mock expects logic configured as in README."""
import io, json, sys, threading, time, uuid, zipfile
from http.server import HTTPServer,BaseHTTPRequestHandler
from concurrent.futures import ThreadPoolExecutor
import httpx
from reportlab.pdfgen.canvas import Canvas

mock='--mock' in sys.argv
base=sys.argv[1]+'/api/v1'
calls=[]
class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        calls.append(self.rfile.read(int(self.headers['Content-Length'])))
        time.sleep(.3)
        self.send_response(200)
        self.end_headers()
        result=dict(score=86,highlights=['有 Vue 项目实践'],gaps=['缺少性能测试经验'],questions=['如何优化首屏加载？'])
        content=json.dumps(result) if len(calls)>1 else 'invalid'
        self.wfile.write(json.dumps(dict(choices=[dict(message=dict(content=content))])).encode())
if mock:
    threading.Thread(target=HTTPServer(('127.0.0.1',9876),Handler).serve_forever,daemon=True).start()
client=httpx.Client(timeout=85,trust_env=False)
def request(token,path,method='GET',data=None,code=200,files=None):
    r=client.request(method,base+path,headers={'Authorization':'Bearer '+(token or 'none')},json=data,files=files)
    assert r.status_code==code,(path,r.status_code,r.text[:120])
    return r.text if 'event-stream' in r.headers['content-type'] else r.json()
def account(role):
    data=dict(role=role,email=uuid.uuid4().hex+'@example.invalid',password=uuid.uuid4().hex)
    request('','/auth/register','POST',data)
    request('','/auth/register','POST',data,409)
    return request('','/auth/login','POST',data)['token']
h,k,s=map(account,['hr','hr','student'])
jobs='/hr/jobs'
job=dict(title='产品研发实习生',company='麦田实验室',location='上海',description='开发校园招聘产品',requirements='Vue')
def create():
    return jobs+'/'+str(request(h,jobs,'POST',job)['id'])
j=create()
other=create()
request(k,j,'PATCH',job,404)
request(s,jobs,code=403)
request(h,j,'PATCH',job)
request(h,j+'/status','PATCH',dict(open=True))
path=j[3:]
request(s,path)
app=path+'/applications'
resume='/student/resume'
def upload(name,b,code=200):
    return request(s,resume+'/file','POST',code=code,files={'file':(name,b)})
upload('bad.pdf',b'junk',400)
upload('bad.docx',b'junk',400)
upload('bad.txt',b'junk',415)
upload('large.pdf',b'x'*(10485761),413)
buf=io.BytesIO()
c=Canvas(buf)
for i,line in enumerate(['Name: Alex','Contact: alex@example.org','Education: Campus','Skills: Vue']):
    c.drawString(70,700-i*25,line)
c.save()
v=upload('demo.pdf',buf.getvalue())
assert v['Name']=='Alex' and v['Skills']=='Vue',v
request(s,app,'POST',code=409)
request(s,resume,'PUT',v)
buf=io.BytesIO()
with zipfile.ZipFile(buf,'w') as z:
    z.writestr('[Content_Types].xml','<Types/>')
    z.writestr('word/document.xml','<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>姓名：陈雨</w:t></w:r></w:p></w:body></w:document>')
v2=upload('demo.docx',buf.getvalue())
assert v2['Name']=='陈雨' and request(s,resume)['current']==v
with ThreadPoolExecutor(4) as pool:
    responses=list(pool.map(lambda _:client.post(base+app,headers={'Authorization':'Bearer '+s}).status_code,range(4)))
assert sorted(responses)==[200,409,409,409],responses
request(s,resume,'PUT',v2)
assert request(s,resume)['current']==v2
a=request(s,'/student/applications')['items'][0]
inbox=j+'/applications'
detail=inbox+'/'+str(a['id'])
request(k,inbox,code=404)
assert request(h,inbox)['items'][0]['name']=='Alex'
assert request(h,detail)['profile']==v
request(k,detail,code=404)
ai=detail+'/analysis'
request(k,ai,'POST',code=404)
request(h,ai.replace(j,other),'POST',code=404)
request(h,other,'DELETE')
request(h,j,'DELETE',code=409)
request(h,j+'/status','PATCH',dict(open=False))
request(s,path,code=404)
request(s,app,'POST',code=409)
if mock:
    assert 'event: error' in request(h,ai,'POST')
    assert request(h,ai)['status']=='failed'
    with ThreadPoolExecutor(2) as pool:
        task=pool.submit(request,h,ai,'POST')
        time.sleep(.12)
        request(h,ai,'POST',code=409)
        assert 'event: result' in task.result()
    assert request(h,ai)['result']['score']==86
    assert 'event: result' in request(h,ai,'POST')
    assert len(calls)==2 and b'alex@example.org' not in calls[0]
print('Portal smoke passed. Mock AI tested:',mock)
