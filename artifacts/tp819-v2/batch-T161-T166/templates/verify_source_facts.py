#!/usr/bin/env python3
"""Verify mapping against local manufacturer documents; these are not redistributed."""
import sys,json,pathlib,zipfile,hashlib,subprocess,re
from html.parser import HTMLParser
class Rows(HTMLParser):
    def __init__(self): super().__init__();self.rows=[];self.row=None;self.cell=None
    def handle_starttag(self,t,a):
        if t=="tr":self.row=[]
        if t=="td" and self.row is not None:self.cell=[]
    def handle_data(self,d):
        if self.cell is not None:self.cell.append(d)
    def handle_endtag(self,t):
        if t=="td" and self.cell is not None:
            self.row.append(" ".join(" ".join(self.cell).split()));self.cell=None
        if t=="tr" and self.row is not None:self.rows.append(self.row);self.row=None
src=pathlib.Path(sys.argv[1]); here=pathlib.Path(__file__).resolve().parent
def lookup(file,pattern,col):
    with zipfile.ZipFile(src/file) as z:
        names=[n for n in z.namelist() if n.endswith(pattern)]; assert len(names)==1,names
        parsed=Rows();parsed.feed(z.read(names[0]).decode("utf-8",errors="replace"))
    return {x[col]:x for x in parsed.rows if len(x)>col and x[col].isdigit()}
def verify_32(task,file,pattern,col,cnt,typ,access):
    rows=lookup(file,pattern,col)
    d=json.load(open(next(here.glob(task+"-*.json")))); checks=0
    for p in d["profiles"]:
        for f in p["fields"]:
            x=rows[str(f["register"])]
            assert x[cnt]=="2" and x[typ]==("S32" if f["data_type"]=="int32" else "U32") and x[access]=="RO",(task,f,x)
            checks+=1
    return checks,rows
n,r=verify_32("T161","stp.zip","parameterlist_en.html",10,11,12,14)
assert "30967" not in r
assert r["30581"][12]=="U32"
print("T161:",n,"official V11 RO/count/type fields; 30581 U32 and 30967 absent verified")
n,r=verify_32("T163","sbs25.zip","modbuslist_en.html",1,2,3,5)
assert "kWh" in r["30531"] and "%" in r["30845"]
print("T163:",n,"official exact SBS25 RO/count/type, units kWh/% verified")
def pdf(f):return subprocess.check_output(["pdftotext","-layout",str(src/f),"-"]).decode()
si=pdf("si.pdf")
assert re.search(r"30775\s+Power in W\s+2\s+S32\s+FIX0\s+RO",si)
assert re.search(r"30845[^\n]+2\s+U32\s+FIX0\s+RO",si)
web=pdf("webbox.pdf")
plant=web.split("5.3       Plant Parameters (Unit ID = 2)")[-1].split("5.4")[0]
assert re.search(r"30775\s+AC active power across all phases \(W\).*?2\s+S32\s+FIX0\s+RO",plant)
assert re.search(r"30531\s+Total yield \(kWh\).*?2\s+U32\s+FIX0\s+RO",plant)
print("T165/T166: official SI and WebBox read-only selected registers confirmed")
g=pdf("general.pdf")
assert "Read Holding Registers" in g and "0x03" in g and "Read Input Registers" in g and "0x04" in g and "0x8000 0000" in g and "0xFFFF FFFF" in g
print("SMA general address/function/data types confirmed, no write mapping emitted")
