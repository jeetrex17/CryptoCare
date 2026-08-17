#!/usr/bin/env python3
"""Generate .excalidraw scenes for the Sealed Referral design.

Output: IP2/diagrams/*.excalidraw  — open at excalidraw.com or with the
VS Code Excalidraw extension. Fully editable; nothing is rasterised.
"""
import json, os, sys

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "out")

# ----------------------------------------------------------------- palette
INK      = "#1e1e1e"
GREY     = "#868e96"
BLUE     = "#1971c2"; BLUE_BG   = "#a5d8ff"
RED      = "#e03131"; RED_BG    = "#ffc9c9"
GREEN    = "#2f9e44"; GREEN_BG  = "#b2f2bb"
ORANGE   = "#f08c00"; ORANGE_BG = "#ffec99"
PURPLE   = "#9c36b5"; PURPLE_BG = "#eebefa"
FAINT    = "#f8f9fa"
PALE     = "#e9ecef"

HAND, SANS, CODE = 1, 2, 3

_ctr = [7000]
def _id():
    _ctr[0] += 1
    return "sr%04d" % _ctr[0]
def _seed():
    _ctr[0] += 13
    return (_ctr[0] * 2654435761) % 2147483647


def text_dims(text, size, font):
    lines = text.split("\n")
    cw = 0.60 * size if font == CODE else 0.53 * size
    w = max((len(l) for l in lines), default=1) * cw
    h = len(lines) * size * 1.25
    return w, h


class Scene:
    def __init__(self):
        self.els = []
        self.bound = {}
        self.ox = 0
        self.oy = 0

    def at(self, ox, oy):
        self.ox, self.oy = ox, oy
        return self

    def _base(self, kind, x, y, w, h, stroke=INK, bg="transparent",
             fill="solid", sw=2, ss="solid", rough=1, opacity=100, group=None):
        return {
            "id": _id(), "type": kind,
            "x": x + self.ox, "y": y + self.oy,
            "width": w, "height": h, "angle": 0,
            "strokeColor": stroke, "backgroundColor": bg,
            "fillStyle": fill, "strokeWidth": sw, "strokeStyle": ss,
            "roughness": rough, "opacity": opacity,
            "groupIds": ([group] if group else []),
            "frameId": None, "roundness": None,
            "seed": _seed(), "version": 1, "versionNonce": _seed(),
            "isDeleted": False, "boundElements": [], "updated": 1,
            "link": None, "locked": False,
        }

    def _mark(self, host_id, entry):
        self.bound.setdefault(host_id, []).append(entry)

    # ---------------------------------------------------------------- shapes
    def box(self, x, y, w, h, text="", stroke=INK, bg="transparent",
            size=16, font=HAND, ss="solid", sw=2, rounded=True, group=None,
            align="center", valign="middle", fill="solid", rough=1):
        el = self._base("rectangle", x, y, w, h, stroke, bg, fill, sw, ss,
                        rough, 100, group)
        if rounded:
            el["roundness"] = {"type": 3}
        self.els.append(el)
        if text:
            self.bind_text(el, text, size=size, font=font, color=stroke,
                           align=align, valign=valign, group=group)
        return el

    def ellipse(self, x, y, w, h, text="", stroke=INK, bg="transparent",
                size=14, font=HAND, group=None):
        el = self._base("ellipse", x, y, w, h, stroke, bg, group=group)
        self.els.append(el)
        if text:
            self.bind_text(el, text, size=size, font=font, color=stroke,
                           group=group)
        return el

    def diamond(self, x, y, w, h, text="", stroke=INK, bg="transparent",
                size=15, font=HAND, group=None):
        el = self._base("diamond", x, y, w, h, stroke, bg, group=group)
        self.els.append(el)
        if text:
            self.bind_text(el, text, size=size, font=font, color=stroke,
                           group=group)
        return el

    def bind_text(self, host, text, size=16, font=HAND, color=INK,
                  align="center", valign="middle", group=None):
        w, h = text_dims(text, size, font)
        tx = host["x"] + (host["width"] - w) / 2
        ty = host["y"] + (host["height"] - h) / 2
        if align == "left":
            tx = host["x"] + 14
        if valign == "top":
            ty = host["y"] + 10
        t = {
            "id": _id(), "type": "text",
            "x": tx, "y": ty, "width": w, "height": h, "angle": 0,
            "strokeColor": color, "backgroundColor": "transparent",
            "fillStyle": "solid", "strokeWidth": 2, "strokeStyle": "solid",
            "roughness": 1, "opacity": 100,
            "groupIds": ([group] if group else []),
            "frameId": None, "roundness": None,
            "seed": _seed(), "version": 1, "versionNonce": _seed(),
            "isDeleted": False, "boundElements": [], "updated": 1,
            "link": None, "locked": False,
            "fontSize": size, "fontFamily": font, "text": text,
            "textAlign": align, "verticalAlign": valign,
            "containerId": host["id"], "originalText": text,
            "lineHeight": 1.25, "autoResize": False,
        }
        self.els.append(t)
        self._mark(host["id"], {"id": t["id"], "type": "text"})
        return t

    def label(self, x, y, text, size=16, color=INK, font=HAND,
              align="left", group=None):
        w, h = text_dims(text, size, font)
        t = {
            "id": _id(), "type": "text",
            "x": x + self.ox, "y": y + self.oy, "width": w, "height": h,
            "angle": 0,
            "strokeColor": color, "backgroundColor": "transparent",
            "fillStyle": "solid", "strokeWidth": 2, "strokeStyle": "solid",
            "roughness": 1, "opacity": 100,
            "groupIds": ([group] if group else []),
            "frameId": None, "roundness": None,
            "seed": _seed(), "version": 1, "versionNonce": _seed(),
            "isDeleted": False, "boundElements": [], "updated": 1,
            "link": None, "locked": False,
            "fontSize": size, "fontFamily": font, "text": text,
            "textAlign": align, "verticalAlign": "top",
            "containerId": None, "originalText": text,
            "lineHeight": 1.25, "autoResize": True,
        }
        self.els.append(t)
        return t

    # ---------------------------------------------------------------- arrows
    def arrow(self, a, b, text=None, color=INK, ss="solid", sw=2,
              side=None, bend=0, size=13, group=None, head="arrow",
              start_head=None):
        p1, p2 = _anchor(a, b, side)
        pts = [[0.0, 0.0]]
        if bend:
            pts.append([(p2[0] - p1[0]) / 2, (p2[1] - p1[1]) / 2 + bend])
        pts.append([p2[0] - p1[0], p2[1] - p1[1]])
        xs = [p[0] for p in pts]; ys = [p[1] for p in pts]
        el = {
            "id": _id(), "type": "arrow",
            "x": p1[0], "y": p1[1],
            "width": max(xs) - min(xs), "height": max(ys) - min(ys),
            "angle": 0,
            "strokeColor": color, "backgroundColor": "transparent",
            "fillStyle": "solid", "strokeWidth": sw, "strokeStyle": ss,
            "roughness": 1, "opacity": 100,
            "groupIds": ([group] if group else []),
            "frameId": None, "roundness": {"type": 2},
            "seed": _seed(), "version": 1, "versionNonce": _seed(),
            "isDeleted": False, "boundElements": [], "updated": 1,
            "link": None, "locked": False,
            "points": pts, "lastCommittedPoint": None,
            "startBinding": {"elementId": a["id"], "focus": 0, "gap": 6},
            "endBinding": {"elementId": b["id"], "focus": 0, "gap": 6},
            "startArrowhead": start_head, "endArrowhead": head,
            "elbowed": False,
        }
        self.els.append(el)
        self._mark(a["id"], {"id": el["id"], "type": "arrow"})
        self._mark(b["id"], {"id": el["id"], "type": "arrow"})
        if text:
            self.bind_text(el, text, size=size, font=HAND, color=color,
                           group=group)
        return el

    def line(self, x1, y1, x2, y2, color=GREY, ss="solid", sw=1, group=None):
        el = self._base("line", x1, y1, abs(x2 - x1), abs(y2 - y1),
                        color, sw=sw, ss=ss, group=group)
        el["roundness"] = {"type": 2}
        el["points"] = [[0.0, 0.0], [float(x2 - x1), float(y2 - y1)]]
        el["lastCommittedPoint"] = None
        el["startBinding"] = None
        el["endBinding"] = None
        el["startArrowhead"] = None
        el["endArrowhead"] = None
        el["elbowed"] = False
        self.els.append(el)
        return el

    # ---------------------------------------------------------------- output
    def dump(self, path):
        for e in self.els:
            if e["id"] in self.bound:
                e["boundElements"] = self.bound[e["id"]]
        doc = {
            "type": "excalidraw", "version": 2,
            "source": "https://excalidraw.com",
            "elements": self.els,
            "appState": {"gridSize": None, "viewBackgroundColor": "#ffffff"},
            "files": {},
        }
        with open(path, "w") as f:
            json.dump(doc, f, indent=1)

        svg_path = path.rsplit(".", 1)[0] + ".svg"
        with open(svg_path, "w") as f:
            f.write(render_svg(self.els))
        print("  %-30s  %4d elements   + %s"
              % (os.path.basename(path), len(self.els),
                 os.path.basename(svg_path)))


def _anchor(a, b, side=None):
    ax, ay = a["x"] + a["width"] / 2, a["y"] + a["height"] / 2
    bx, by = b["x"] + b["width"] / 2, b["y"] + b["height"] / 2
    dx, dy = bx - ax, by - ay
    horiz = side == "h" or (side is None and
                            abs(dx) / max(a["width"], 1) >= abs(dy) / max(a["height"], 1))
    if horiz:
        if dx >= 0:
            return (a["x"] + a["width"], ay), (b["x"], by)
        return (a["x"], ay), (b["x"] + b["width"], by)
    if dy >= 0:
        return (ax, a["y"] + a["height"]), (bx, b["y"])
    return (ax, a["y"]), (bx, b["y"] + b["height"])


def title(s, x, y, main, sub=None):
    s.label(x, y, main, size=32, font=SANS, color=INK)
    if sub:
        s.label(x, y + 44, sub, size=16, font=HAND, color=GREY)


# =====================================================================  01
def scene_network(s):
    title(s, 20, 40, "1 · Fabric network topology",
          "Three orgs, one channel, three chaincodes. The Ombudsman peer stores nothing — it exists only to sign or refuse.")

    stu = s.box(20, 360, 250, 110,
                "Student\nno MSP\nno Fabric identity\nno certificate",
                stroke=GREY, bg=FAINT, ss="dashed", size=14)
    reg = s.box(20, 685, 250, 110,
                "Registrar\n(admin)\nbuilds + publishes\nthe enrolment tree",
                stroke=ORANGE, bg=ORANGE_BG, size=14)

    ch = s.box(340, 200, 1520, 700, "", stroke=BLUE, ss="dashed", sw=1,
               rough=0)
    s.label(364, 216, "channel:  counselling", size=18, font=CODE, color=BLUE)

    orgs = [
        (380, BLUE, BLUE_BG,
         "CounsellingOrg\n\nMSP   CounsellingMSP\npeers  peer0, peer1\nCA     ca.counselling\n\nprivate data held\n  col_identity\n  col_referral"),
        (900, ORANGE, ORANGE_BG,
         "AuthorityOrg\n\nMSP   AuthorityMSP\npeers  peer0\nCA     ca.authority\n\nprivate data held\n  col_referral\n  (no identity, ever)"),
        (1420, PURPLE, PURPLE_BG,
         "OmbudsmanOrg\n\nMSP   OmbudsmanMSP\npeers  peer0\nCA     ca.ombudsman\n\nprivate data held\n  — nothing —\nendorsement only"),
    ]
    orgboxes = []
    for x, st, bg, txt in orgs:
        orgboxes.append(s.box(x, 270, 400, 290, txt, stroke=st, bg=bg,
                              size=15, font=CODE, align="left"))

    ccs = [
        (380, GREEN, GREEN_BG, "registry-cc",
         "root~<epoch>  ·  vk~referral",
         "AND(CounsellingMSP, OmbudsmanMSP)"),
        (900, BLUE, BLUE_BG, "case-cc",
         "case~ · ref~ · null~  +  groth16.Verify",
         "OR(CounsellingMSP, AuthorityMSP)"),
        (1420, RED, RED_BG, "audit-cc",
         "receipt~<caseId>~<txId>",
         "AND(CounsellingMSP, OmbudsmanMSP)"),
    ]
    ccboxes = []
    for x, st, bg, name, holds, pol in ccs:
        b = s.box(x, 650, 400, 180, "", stroke=st, bg=bg, sw=2)
        s.label(x + 20, 670, name, size=22, font=CODE, color=st)
        s.label(x + 20, 710, "holds", size=12, font=HAND, color=GREY)
        s.label(x + 20, 728, holds, size=13, font=CODE, color=INK)
        s.label(x + 20, 766, "endorsement policy", size=12, font=HAND,
                color=GREY)
        s.label(x + 20, 784, pol, size=13, font=CODE, color=st)
        ccboxes.append(b)

    s.arrow(ccboxes[1], ccboxes[2], "invokes", color=RED, side="h", size=14)
    s.label(1180, 852, "InvokeChaincode(WriteReceipt)", size=12, font=CODE,
            color=RED)
    s.arrow(reg, ccboxes[0], "PublishRoot\nPublishVK", color=ORANGE,
            ss="dashed", size=12)
    s.arrow(stu, orgboxes[0], "proof blob\n(off-band)", color=GREY,
            ss="dashed", size=12)

    ord_ = s.box(20, 950, 1840, 92,
                 "OrdererOrg  ·  Raft, 1 node (MVP; production wants 3 across orgs)  ·  crash-fault-tolerant, not Byzantine",
                 stroke=GREY, bg=PALE, size=16)
    s.line(1100, 900, 1100, 950, color=GREY)

    note = s.box(20, 1090, 1840, 110, "", stroke=RED, bg="#fff5f5", ss="dashed",
                 sw=1)
    s.label(44, 1108, "Why three chaincodes and not one", size=17, font=SANS,
            color=RED)
    s.label(44, 1136,
            "A write into a chaincode's namespace is validated against THAT chaincode's endorsement policy, whoever issued the write.\n"
            "So case-cc invokes audit-cc, the receipt lands in audit-cc's namespace, and Fabric demands an Ombudsman signature at commit.",
            size=14, font=HAND, color=INK)


# =====================================================================  02
def scene_flow(s):
    title(s, 60, 40, "2 · Referral flow — end to end",
          "The path a case takes from the counselling room to the Dean, and exactly what each party ends up holding.")

    cols = [
        (60,   BLUE,   BLUE_BG,   "Student CLI",       "offline prover\nholds sk + merkle path\ngets caseId + root\nfrom the counsellor\nnever touches Fabric"),
        (480,  BLUE,   BLUE_BG,   "Counsellor CLI",    "CounsellingMSP\nknows the student\nsubmits the tx"),
        (900,  GREEN,  GREEN_BG,  "Endorsing peers\ncase-cc", "read vk + root\ngroth16.Verify\ncheck nullifier\nunspent"),
        (1320, GREY,   PALE,      "Orderer + commit",  "endorsement policy\nMVCC read-set check\nVALID / INVALID"),
        (1740, ORANGE, ORANGE_BG, "Authority CLI",     "AuthorityMSP\nDean / committee\nreads col_referral"),
    ]
    boxes = []
    for x, st, bg, name, detail in cols:
        b = s.box(x, 150, 250, 110, name, stroke=st, bg=bg, size=18)
        s.box(x, 300, 250, 130, detail, stroke=st, bg="transparent", ss="dashed",
              sw=1, size=14, font=CODE)
        boxes.append(b)

    s.arrow(boxes[0], boxes[1], "①  proof +\npublic inputs", color=BLUE,
            side="h", size=13)
    s.arrow(boxes[1], boxes[2], "②  Refer(...)\nproposal", color=INK,
            side="h", size=13)
    s.arrow(boxes[2], boxes[3], "③  signed\nRW-set", color=GREEN,
            side="h", size=13)
    s.arrow(boxes[3], boxes[4], "④  committed\nblock", color=GREY,
            side="h", size=13)

    s.label(60, 490, "What is actually on the wire", size=20, font=SANS)
    wire = [
        (60,   "public inputs", "root\nnullifier\ndept = CS\ncaseId", BLUE),
        (480,  "the proof", "~200 bytes\nGroth16 / BN254", PURPLE),
        (900,  "col_referral (PDC)", "case summary\ncontentHash\nno name", ORANGE),
        (1320, "world state", "ref~<caseId>~<seq>\nnull~<hex>", GREEN),
        (1740, "public ledger", "hash of the PDC\npayload only", GREY),
    ]
    for x, head, body, col in wire:
        s.box(x, 530, 250, 130, "", stroke=col, bg="transparent", sw=1)
        s.label(x + 18, 546, head, size=15, font=SANS, color=col)
        s.label(x + 18, 574, body, size=14, font=CODE, color=INK)

    s.label(60, 710, "What each party learns", size=20, font=SANS)
    learn = [
        (60,   GREEN,  GREEN_BG,  "Counsellor",
         "everything\n— by design, this is\nhow counselling works"),
        (750,  ORANGE, ORANGE_BG, "Authority (Dean)",
         "the case + dept = CS\n1 of 1,024 students\nno name, no roll no."),
        (1440, PURPLE, PURPLE_BG, "Ombudsman",
         "that an identity lookup\nwas requested, and why\n— not the notes"),
    ]
    for x, st, bg, head, body in learn:
        s.box(x, 750, 550, 130, "", stroke=st, bg=bg)
        s.label(x + 22, 768, head, size=18, font=SANS, color=st)
        s.label(x + 22, 798, body, size=15, font=HAND, color=INK)

    hole = s.box(60, 920, 1930, 118, "", stroke=RED, bg="#fff5f5",
                 ss="dashed", sw=1)
    s.label(84, 938, "Known hole — state this in the report, do not let a reviewer find it",
            size=17, font=SANS, color=RED)
    s.label(84, 968,
            "The counsellor's client receives the identity in the endorsement response, before ordering. They could read it and abandon the tx.\n"
            "The MVP does not close this. The fix is threshold encryption: the Ombudsman releases its decryption share only on the commit event.",
            size=14, font=HAND, color=INK)


# =====================================================================  03
def scene_gate(s):
    title(s, 60, 40, "3 · The Ombudsman gate",
          "The whole thesis: a student's identity cannot be revealed silently. Two paths through ResolveIdentity.")

    top = s.box(560, 140, 620, 88,
                "ResolveIdentity(caseId, reason)\ninvoked by a counsellor",
                stroke=INK, bg=PALE, size=18)

    # ---- left: legitimate
    panelL = s.box(60, 280, 760, 900, "", stroke=GREEN, bg="#f4fce3",
                   ss="dashed", sw=1)
    s.label(88, 300, "✓   Legitimate — both endorsements collected",
            size=22, font=SANS, color=GREEN)

    L = []
    steps_l = [
        "client sends the proposal to\npeer0.counselling  AND  peer0.ombudsman",
        "both peers execute case-cc,\nwhich calls audit-cc.WriteReceipt(...)",
        "both return a signed read-write set\n— the write lands in audit-cc's namespace",
        "validation: audit-cc policy needs\nCounselling ∧ Ombudsman   ✓ satisfied",
        "COMMITTED\nreceipt~<caseId>~<txId> is on the ledger, forever\nand the identity is returned to the counsellor",
    ]
    y = 350
    for i, t in enumerate(steps_l):
        h = 108 if i == 4 else 88
        bg = GREEN_BG if i == 4 else "#ffffff"
        L.append(s.box(96, y, 690, h, t, stroke=GREEN, bg=bg, size=15,
                       font=CODE if i < 4 else HAND))
        y += h + 62
    for a, b in zip(L, L[1:]):
        s.arrow(a, b, color=GREEN, side="v")

    # ---- right: attack
    panelR = s.box(900, 280, 760, 900, "", stroke=RED, bg="#fff5f5",
                   ss="dashed", sw=1)
    s.label(928, 300, "✗   Attack — counsellor endorses alone",
            size=22, font=SANS, color=RED)

    R = []
    steps_r = [
        "client sends the proposal to\npeer0.counselling  ONLY",
        "that peer executes case-cc,\nwhich calls audit-cc.WriteReceipt(...)",
        "one signature. the client submits anyway.\nthe orderer does not check policies — it orders",
        "validation: audit-cc policy needs\nCounselling ∧ Ombudsman   ✗ NOT satisfied",
        "MARKED INVALID\nno receipt is written — and because Fabric validates\na transaction atomically, no identity is written either.\nthe failed attempt stays visible in the block, forever",
    ]
    y = 350
    for i, t in enumerate(steps_r):
        h = 128 if i == 4 else 88
        bg = RED_BG if i == 4 else "#ffffff"
        R.append(s.box(936, y, 690, h, t, stroke=RED, bg=bg, size=15,
                       font=CODE if i < 4 else HAND))
        y += h + 62
    for a, b in zip(R, R[1:]):
        s.arrow(a, b, color=RED, side="v")

    s.arrow(top, panelL, color=GREEN)
    s.arrow(top, panelR, color=RED)

    # ---- the mechanism note
    n = s.box(60, 1240, 1600, 210, "", stroke=PURPLE, bg="#fdf4ff", sw=1)
    s.label(88, 1262, "The Fabric detail that makes this work", size=20,
            font=SANS, color=PURPLE)
    s.label(88, 1298,
            "The obvious approach is key-level endorsement — SetStateValidationParameter(key, policy) — to demand an Ombudsman\n"
            "signature on receipt~* keys.  IT DOES NOT WORK.  Key-level policies are evaluated against the policy that existed BEFORE the\n"
            "transaction. A receipt key that has never existed has no policy yet, so validation falls back to the chaincode-level policy —\n"
            "which a counsellor alone satisfies. You cannot protect the creation of a key with a policy set in the same tx that creates it.",
            size=15, font=HAND, color=INK)
    s.label(88, 1400,
            "What does work:  a write into a chaincode's namespace is validated against THAT chaincode's policy, regardless of the caller.",
            size=15, font=SANS, color=PURPLE)

    demo = s.box(60, 1490, 1600, 96, "", stroke=INK, bg=PALE, sw=2)
    s.label(88, 1510, "$  docker stop peer0.ombudsman", size=22, font=CODE,
            color=INK)
    s.label(88, 1546,
            "Referrals keep working. Identity lookup stops working. That single fact is the project.",
            size=16, font=HAND, color=GREY)


# =====================================================================  04
def scene_zk(s):
    title(s, 60, 40, "4 · Zero-knowledge layer — gnark / Groth16",
          "\"I am an enrolled CS student, here is a nullifier so you can spot a replay, and that tells you nothing else about me.\"")

    # ---- merkle tree
    s.label(60, 150, "Merkle tree of enrolled students", size=18, font=SANS)
    s.label(60, 176, "drawn at depth 3; the real tree is depth 10 = 1,024 leaves",
            size=13, font=HAND, color=GREY)

    root = s.ellipse(250, 210, 130, 54, "root", stroke=GREEN, bg=GREEN_BG,
                     size=15)
    n0 = s.ellipse(120, 320, 110, 50, "h01", stroke=GREY, bg="#ffffff", size=13)
    n1 = s.ellipse(400, 320, 110, 50, "h23", stroke=GREY, bg="#ffffff", size=13)
    leaves = []
    for i, x in enumerate([50, 190, 330, 470]):
        hot = (i == 2)
        leaves.append(s.ellipse(x, 430, 106, 48, "L%d" % i,
                                stroke=(BLUE if hot else GREY),
                                bg=(BLUE_BG if hot else "#ffffff"), size=13))
    for a, b in [(root, n0), (root, n1), (n0, leaves[0]), (n0, leaves[1]),
                 (n1, leaves[2]), (n1, leaves[3])]:
        s.arrow(b, a, color=GREY, sw=1, head=None)
    s.label(56, 500, "leaf = MiMC(nym, dept, year, hostel)", size=14,
            font=CODE, color=BLUE)
    s.label(56, 522, "path = [L3, h01]   idx = [0, 1]   ← private witness",
            size=14, font=CODE, color=RED)

    # ---- inputs
    priv = s.box(700, 200, 400, 220, "", stroke=RED, bg="#fff5f5", ss="dashed")
    s.label(722, 218, "PRIVATE  witness", size=17, font=SANS, color=RED)
    s.label(722, 248, "Sk        student secret\nPath[10]  merkle siblings\nIdx[10]   left/right bits\nYear      in the leaf, never shown\nHostel    in the leaf, never shown",
            size=14, font=CODE, color=INK)
    s.label(722, 386, "never leaves the laptop", size=14, font=HAND, color=RED)

    pub = s.box(700, 460, 400, 200, "", stroke=BLUE, bg="#e7f5ff")
    s.label(722, 478, "PUBLIC  inputs", size=17, font=SANS, color=BLUE)
    s.label(722, 508, "Root       must match the ledger\nNullifier  MiMC(Sk, CaseId)\nDept       the one disclosed attribute\nCaseId     binds proof to this case",
            size=14, font=CODE, color=INK)
    s.label(722, 626, "goes on the ledger", size=14, font=HAND, color=BLUE)

    # ---- circuit
    circ = s.box(1200, 250, 470, 400, "", stroke=PURPLE, bg=PURPLE_BG)
    s.label(1224, 268, "ReferralCircuit", size=22, font=CODE, color=PURPLE)
    s.label(1224, 302, "four constraints, each doing a job", size=13,
            font=HAND, color=GREY)
    s.label(1224, 336,
            "nym  = MiMC(Sk)\n\nleaf = MiMC(nym, Dept, Year, Hostel)\n\nMerkleVerify(leaf, Path, Idx) == Root\n\nNullifier == MiMC(Sk, CaseId)",
            size=15, font=CODE, color=INK)
    s.label(1224, 560,
            "① binds secret to registrar's commitment\n② you cannot claim a dept that isn't yours\n③ enrolled, without saying which leaf\n④ same case → replay caught; other case → unlinkable",
            size=13, font=HAND, color=PURPLE)

    s.arrow(priv, circ, color=RED, side="h")
    s.arrow(pub, circ, color=BLUE, side="h")

    proof = s.box(1200, 730, 470, 80,
                  "proof   ≈ 200 bytes", stroke=PURPLE, bg="#ffffff",
                  size=20, font=CODE)
    s.arrow(circ, proof, "groth16.Prove\non the student's laptop", color=PURPLE,
            side="v", size=13)

    # ---- chaincode verification
    ver = s.box(700, 870, 970, 300, "", stroke=GREEN, bg="#f4fce3")
    s.label(724, 890, "Verified inside case-cc, on every endorsing peer",
            size=20, font=SANS, color=GREEN)
    s.label(724, 926,
            "1.   vk := GetState(\"vk~referral\")                  the verifying key is on-chain\n"
            "2.   assert root == GetState(\"root~<epoch>\")        ← THE CHECK PEOPLE FORGET\n"
            "3.   groth16.Verify(proof, vk, publicWitness)\n"
            "4.   assert GetState(\"null~<nullifier>\") == nil     read set → MVCC does the rest\n"
            "5.   PutState(\"null~<nullifier>\") + PutPrivateData(col_referral, ...)",
            size=15, font=CODE, color=INK)
    s.label(724, 1092,
            "Without step 2 a prover supplies their own root, builds a tree containing whatever leaf they like, and produces a\n"
            "perfectly valid proof about a tree nobody trusts. A proof is only as meaningful as the root it is anchored to.",
            size=14, font=HAND, color=RED)
    s.arrow(proof, ver, color=PURPLE, side="v")

    # ---- artifacts
    s.label(60, 620, "Where the artifacts live", size=18, font=SANS)
    arts = [
        (60,  "proving key",   "MB range",     "ships with the student CLI",   RED),
        (60,  "verifying key", "KB",           "ON-CHAIN at vk~referral",      GREEN),
        (60,  "proof",         "≈200 bytes", "transaction argument",      PURPLE),
    ]
    y = 660
    for x, name, size_, where, col in arts:
        s.box(x, y, 560, 74, "", stroke=col, bg="#ffffff", sw=1)
        s.label(x + 18, y + 12, name, size=17, font=CODE, color=col)
        s.label(x + 18, y + 40, size_ + "   ·   " + where, size=14,
                font=HAND, color=INK)
        y += 90

    s.label(60, 940,
            "Changing the verifying key is itself a transaction requiring\nCounselling ∧ Ombudsman. Nobody swaps in a key that validates\nforged proofs without leaving a record.",
            size=15, font=HAND, color=GREEN)

    setup = s.box(60, 1050, 560, 190, "", stroke=ORANGE, bg="#fff9db", sw=1)
    s.label(84, 1068, "The trusted setup problem", size=17, font=SANS,
            color=ORANGE)
    s.label(84, 1098,
            "Groth16 needs a per-circuit setup. Whoever runs it\ncould forge proofs if they keep the toxic waste.\n\n"
            "For the MVP: run it once and SAY SO. \"Setup was\nperformed by the development team; production\nrequires a multi-party ceremony.\"",
            size=14, font=HAND, color=INK)


# =====================================================================  05
def scene_state(s):
    title(s, 60, 40, "5 · State model and visibility",
          "Nothing identifying is ever in a world state key or value. Identity lives only in a private data collection.")

    s.label(60, 150, "Public world state — replicated to all three orgs",
            size=20, font=SANS, color=BLUE)
    ns = [
        (60,   GREEN, "registry-cc",
         "root~<epoch>       {root, treeSize, publishedBy, txTime}\nvk~referral        groth16 verifying key bytes"),
        (60,   BLUE,  "case-cc",
         "case~<caseId>      {status, counsellorMSP, createdDay}\nnull~<hex>         {caseId, spentAtDay}  ← existence = spent\nref~<caseId>~<seq> {authorityMSP, dept, nullifier, contentHash}"),
        (60,   RED,   "audit-cc",
         "receipt~<id>~<tx>  {requester, requesterMSP, reason, txTime}"),
    ]
    y = 190
    for x, col, name, keys in ns:
        h = 66 + 22 * len(keys.split("\n"))
        s.box(x, y, 1000, h, "", stroke=col, bg="#ffffff", sw=2)
        s.label(x + 20, y + 14, name, size=19, font=CODE, color=col)
        s.label(x + 20, y + 46, keys, size=14, font=CODE, color=INK)
        y += h + 26

    s.label(60, y + 10,
            "All keys are composite keys. GetStateByPartialCompositeKey(\"receipt\", [caseId]) lists every identity\naccess on a case — that range query IS the student's audit view.",
            size=15, font=HAND, color=GREY)

    # ---- PDCs
    s.label(1120, 150, "Private data collections", size=20, font=SANS,
            color=PURPLE)
    p1 = s.box(1120, 190, 620, 210, "", stroke=BLUE, bg="#e7f5ff")
    s.label(1142, 208, "col_identity", size=19, font=CODE, color=BLUE)
    s.label(1142, 240,
            "policy           OR('CounsellingMSP.member')\nmemberOnlyRead   true\nmemberOnlyWrite  true\nblockToLive      0",
            size=14, font=CODE, color=INK)
    s.label(1142, 340, "student name, roll number, session notes\nthese bytes are never gossiped to an Authority peer",
            size=14, font=HAND, color=BLUE)

    p2 = s.box(1120, 426, 620, 210, "", stroke=ORANGE, bg="#fff9db")
    s.label(1142, 444, "col_referral", size=19, font=CODE, color=ORANGE)
    s.label(1142, 476,
            "policy           OR('CounsellingMSP.member',\n                    'AuthorityMSP.member')\nmemberOnlyRead   true\nmemberOnlyWrite  false",
            size=14, font=CODE, color=INK)
    s.label(1142, 576, "case content the Dean needs, with no name attached",
            size=14, font=HAND, color=ORANGE)

    led = s.box(1120, 664, 620, 120, "", stroke=GREY, bg=PALE, sw=1)
    s.label(1142, 682, "on the public ledger", size=17, font=SANS, color=GREY)
    s.label(1142, 710,
            "only the HASH of each private payload.\nThat is what makes the content tamper-evident\nwithout publishing it — integrity and\nconfidentiality from the same primitive.",
            size=14, font=HAND, color=INK)

    # ---- visibility matrix
    my = 800
    s.label(60, my, "Who can see what", size=20, font=SANS)
    cols = ["identity", "session\nnotes", "referral\ncontent", "dept", "receipts", "ledger\nhashes"]
    rows = [
        ("Counsellor",      ["✓", "✓", "✓", "✓", "✓", "✓"], BLUE),
        ("Authority / Dean", ["✗", "✗", "✓", "✓", "✓", "✓"], ORANGE),
        ("Ombudsman",       ["✗", "✗", "✗", "✓", "✓", "✓"], PURPLE),
        ("Anyone on channel", ["✗", "✗", "✗", "✓", "✓", "✓"], GREY),
    ]
    cw, rh, x0, y0 = 190, 66, 400, my + 46
    for j, c in enumerate(cols):
        s.box(x0 + j * cw, y0, cw, rh, c, stroke=GREY, bg=PALE, size=14,
              rounded=False, sw=1)
    for i, (name, cells, col) in enumerate(rows):
        yy = y0 + rh + i * rh
        s.box(60, yy, 320, rh, name, stroke=col, bg="#ffffff", size=16,
              rounded=False, sw=1)
        for j, v in enumerate(cells):
            ok = v == "✓"
            s.box(x0 + j * cw, yy, cw, rh, v,
                  stroke=(GREEN if ok else RED),
                  bg=("#ffffff" if ok else RED_BG), size=20, rounded=False,
                  sw=1)
    s.box(60, y0, 320, rh, "", stroke=GREY, bg=PALE, rounded=False, sw=1)

    ny = y0 + rh * 5 + 30
    s.label(60, ny,
            "The Authority row is the point of the project: dept = CS narrows a referral to 1 of ~1,024 students,\n"
            "and no amount of access on the Authority's own peer widens it, because the identity bytes are not there to read.",
            size=15, font=HAND, color=INK)

    con = s.box(60, ny + 66, 1680, 104, "", stroke=RED, bg="#fff5f5",
                ss="dashed", sw=1)
    s.label(84, ny + 84, "The honest concession", size=17, font=SANS, color=RED)
    s.label(84, ny + 112,
            "Storing session notes in a private data collection is a replicated database with extra steps. Say so in the report.\n"
            "Fabric earns its place on the ACCESS-CONTROL side — programmable multi-party consent, infrastructure-level segregation,\n"
            "an append-only log the counselling office cannot rewrite — not on the storage side. Claiming more damages the claims that are real.",
            size=14, font=HAND, color=INK)


# =====================================================================  svg
# Excalidraw's own exporter needs a browser, so we render the same element
# list ourselves. Output is clean vector rather than the sketchy look —
# better for a printed report. For the hand-drawn style, open the
# .excalidraw file at excalidraw.com and use File -> Export image -> SVG.

FONT_STACK = {
    HAND: "Segoe UI, Helvetica Neue, Helvetica, Arial, sans-serif",
    SANS: "Segoe UI, Helvetica Neue, Helvetica, Arial, sans-serif",
    CODE: "SFMono-Regular, Menlo, Consolas, DejaVu Sans Mono, monospace",
}
DASH = {"solid": None, "dashed": "10 8", "dotted": "2 6"}


def esc(t):
    return (t.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))


def _pts(el):
    return [(el["x"] + px, el["y"] + py) for px, py in el["points"]]


def _shrink(pts, g):
    """Pull the ends back by g px so arrows don't touch their boxes."""
    if len(pts) < 2 or g <= 0:
        return pts
    pts = [list(p) for p in pts]
    for i, j in ((0, 1), (-1, -2)):
        ax, ay = pts[i]; bx, by = pts[j]
        dx, dy = bx - ax, by - ay
        d = (dx * dx + dy * dy) ** 0.5
        if d > g * 2:
            pts[i] = [ax + dx / d * g, ay + dy / d * g]
    return [tuple(p) for p in pts]


def _head(p_prev, p_end, size=13, spread=0.42):
    import math
    ang = math.atan2(p_end[1] - p_prev[1], p_end[0] - p_prev[0])
    out = []
    for s in (+1, -1):
        a = ang + math.pi + s * spread
        out.append((p_end[0] + math.cos(a) * size,
                    p_end[1] + math.sin(a) * size))
    return out


def _stroke_attrs(el):
    a = ['stroke="%s"' % el["strokeColor"],
         'stroke-width="%s"' % el["strokeWidth"],
         'stroke-linecap="round"', 'stroke-linejoin="round"']
    d = DASH.get(el["strokeStyle"])
    if d:
        a.append('stroke-dasharray="%s"' % d)
    if el["opacity"] != 100:
        a.append('opacity="%s"' % (el["opacity"] / 100.0))
    return " ".join(a)


def _fill(el):
    bg = el["backgroundColor"]
    return 'fill="none"' if bg in (None, "transparent") else 'fill="%s"' % bg


def render_svg(els, pad=48):
    by_id = {e["id"]: e for e in els}

    # ---- bounds
    xs, ys = [], []
    for e in els:
        if e["type"] in ("arrow", "line"):
            for px, py in _pts(e):
                xs.append(px); ys.append(py)
        else:
            xs += [e["x"], e["x"] + e["width"]]
            ys += [e["y"], e["y"] + e["height"]]
    minx, miny = min(xs) - pad, min(ys) - pad
    w, h = max(xs) - minx + pad, max(ys) - miny + pad

    o = ['<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" '
         'viewBox="%.1f %.1f %.1f %.1f" font-kerning="normal">'
         % (round(w), round(h), minx, miny, w, h),
         '<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#ffffff"/>'
         % (minx, miny, w, h)]

    for e in els:
        t = e["type"]
        st, fl = _stroke_attrs(e), _fill(e)

        if t == "rectangle":
            r = 0
            if e.get("roundness"):
                r = min(min(e["width"], e["height"]) * 0.22, 28)
            o.append('<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" '
                     'rx="%.1f" %s %s/>'
                     % (e["x"], e["y"], e["width"], e["height"], r, fl, st))

        elif t == "ellipse":
            o.append('<ellipse cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" %s %s/>'
                     % (e["x"] + e["width"] / 2, e["y"] + e["height"] / 2,
                        e["width"] / 2, e["height"] / 2, fl, st))

        elif t == "diamond":
            cx, cy = e["x"] + e["width"] / 2, e["y"] + e["height"] / 2
            pts = [(cx, e["y"]), (e["x"] + e["width"], cy),
                   (cx, e["y"] + e["height"]), (e["x"], cy)]
            o.append('<polygon points="%s" %s %s/>'
                     % (" ".join("%.1f,%.1f" % p for p in pts), fl, st))

        elif t in ("arrow", "line"):
            pts = _shrink(_pts(e), 6 if t == "arrow" else 0)
            if len(pts) == 3:   # bent arrow — draw it as a curve, not a V
                o.append('<path d="M %.1f %.1f Q %.1f %.1f %.1f %.1f" '
                         'fill="none" %s/>'
                         % (pts[0][0], pts[0][1], pts[1][0], pts[1][1],
                            pts[2][0], pts[2][1], st))
            else:
                o.append('<polyline points="%s" fill="none" %s/>'
                         % (" ".join("%.1f,%.1f" % p for p in pts), st))
            if e.get("endArrowhead"):
                for hp in _head(pts[-2], pts[-1]):
                    o.append('<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" %s/>'
                             % (pts[-1][0], pts[-1][1], hp[0], hp[1], st))
            if e.get("startArrowhead"):
                for hp in _head(pts[1], pts[0]):
                    o.append('<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" %s/>'
                             % (pts[0][0], pts[0][1], hp[0], hp[1], st))

        elif t == "text":
            fs, lh = e["fontSize"], e["fontSize"] * e["lineHeight"]
            lines = e["text"].split("\n")
            tw, th = e["width"], len(lines) * lh
            host = by_id.get(e.get("containerId") or "")

            # arrow labels: Excalidraw re-centres these on the path, so do
            # the same rather than trusting the stored x/y
            if host and host["type"] == "arrow":
                p = _pts(host)
                mid = p[len(p) // 2] if len(p) % 2 else \
                    ((p[0][0] + p[-1][0]) / 2, (p[0][1] + p[-1][1]) / 2)
                tx, ty = mid[0] - tw / 2, mid[1] - th / 2
                o.append('<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" '
                         'rx="4" fill="#ffffff"/>'
                         % (tx - 6, ty - 3, tw + 12, th + 6))
            else:
                tx, ty = e["x"], e["y"]

            anchor = {"center": "middle", "right": "end"}.get(
                e["textAlign"], "start")
            ax = tx + (tw / 2 if anchor == "middle" else
                       (tw if anchor == "end" else 0))
            weight = "600" if e["fontFamily"] == SANS else "normal"
            o.append('<text x="%.1f" y="%.1f" font-family="%s" font-size="%d" '
                     'font-weight="%s" fill="%s" text-anchor="%s" '
                     'xml:space="preserve">'
                     % (ax, ty, FONT_STACK[e["fontFamily"]], fs, weight,
                        e["strokeColor"], anchor))
            for i, ln in enumerate(lines):
                o.append('<tspan x="%.1f" y="%.1f">%s</tspan>'
                         % (ax, ty + i * lh + fs * 0.92, esc(ln)))
            o.append('</text>')

    o.append('</svg>')
    return "\n".join(o)


# =====================================================================  main
SCENES = [
    ("01-network.excalidraw",      scene_network, 1480),
    ("02-referral-flow.excalidraw", scene_flow,   1120),
    ("03-ombudsman-gate.excalidraw", scene_gate,  1700),
    ("04-zk-circuit.excalidraw",   scene_zk,      1300),
    ("05-state-model.excalidraw",  scene_state,   1400),
]

def main():
    out = sys.argv[1] if len(sys.argv) > 1 else OUT
    os.makedirs(out, exist_ok=True)
    print("writing to %s" % out)

    for fname, fn, _h in SCENES:
        s = Scene()
        fn(s)
        s.dump(os.path.join(out, fname))

    # one canvas with everything, stacked
    combined = Scene()
    oy = 0
    for fname, fn, h in SCENES:
        combined.at(0, oy)
        fn(combined)
        oy += h + 260
    combined.dump(os.path.join(out, "00-all.excalidraw"))

main()
