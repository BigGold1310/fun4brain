#!/usr/bin/env python3
"""Parse MySQL dump INSERT tuples into Python values. Pure text parsing; nothing is executed."""
import re, gzip, io

def _rows_from_values(s, i):
    """Parse the VALUES (..),(..); section starting at index i. Yields tuples."""
    n=len(s)
    while i < n:
        while i<n and s[i] in ' \t\r\n': i+=1
        if i>=n or s[i]==';': return
        if s[i]!='(':
            i+=1; continue
        i+=1
        row=[]; cur=''; in_str=False
        while i<n:
            c=s[i]
            if in_str:
                if c=='\\':
                    nxt=s[i+1] if i+1<n else ''
                    cur+={'n':'\n','t':'\t','r':'\r','0':'\0','\\':'\\',"'":"'",'"':'"','Z':'\x1a'}.get(nxt,nxt)
                    i+=2; continue
                if c=="'":
                    in_str=False; i+=1; continue
                cur+=c; i+=1; continue
            if c=="'":
                in_str=True; i+=1; continue
            if c==',':
                row.append(cur.strip()); cur=''; i+=1; continue
            if c==')':
                row.append(cur.strip()); i+=1
                yield [None if v=='NULL' else v for v in row]
                break
            cur+=c; i+=1
        # skip to next ( or ;
        while i<n and s[i] not in '(;': i+=1

def table_rows(path, table):
    opener = gzip.open if path.endswith('.gz') else open
    with opener(path,'rt',encoding='utf-8',errors='replace') as f:
        data=f.read()
    pat=re.compile(r'INSERT(?:\s+IGNORE)?\s+INTO\s+`'+re.escape(table)+r'`\s*(?:\([^)]*\))?\s*VALUES\s*',re.I)
    for m in pat.finditer(data):
        yield from _rows_from_values(data, m.end())

def columns(path, table):
    opener = gzip.open if path.endswith('.gz') else open
    with opener(path,'rt',encoding='utf-8',errors='replace') as f:
        data=f.read()
    m=re.search(r'CREATE TABLE (?:IF NOT EXISTS )?`'+re.escape(table)+r'` \((.*?)\n\) ENGINE',data,re.S)
    if not m: return []
    return re.findall(r'^\s+`([a-z_0-9]+)`',m.group(1),re.M|re.I)
