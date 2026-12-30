package main

import (
	"context"
	"encoding/json"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
	"os"
	"strings"
	"testing"
	"time"
)

// Inspect the real element at each terminal cell, then drive only terminal
// mouse events. Verify effects inside the game, not just its outer dialog.
func TestSiteGameControls(t *testing.T) {
	site := os.Getenv("JH_TEST_LOCAL_SITE")
	if !strings.HasPrefix(site, "http://127.0.0.1:") || os.Getenv("JH_TEST_PEER_SITE") == "" {
		t.Skip("local browser fixture only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	s, _, e := login(ctx, site, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	m := newModel(ctx, site, "chat")
	m.g = 8
	m.s = s
	m.siteGuide = true
	m.cell = cellSize{8, 16}
	m.w, m.h = 132, 45
	frame := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			return
		}
		f := cmd().(pageFrame)
		if f.err != nil {
			t.Fatal(f.err)
		}
		m.Update(f)
		m.View()
	}
	frame(m.enterSite())
	p := m.siteView
	defer p.cancel()
	eval := func(expr string) string {
		t.Helper()
		v, err := cd.Run(p.ctx, cd.Evaluate[string]("(()=>{try{return String("+expr+")}catch{return ''}})()"))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	wait := func(expr string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(90 * time.Millisecond) {
			if eval("!!("+expr+")") == "true" {
				return
			}
		}
		t.Fatal("missing", expr, eval("document.body.innerText.slice(-150)"))
	}
	click := func(root, sel string) {
		t.Helper()
		wait(root + ".querySelector(" + fmt.Sprintf("%q", sel) + ")")
		time.Sleep(200 * time.Millisecond)
		frame(m.siteInput())
		script := fmt.Sprintf(`(()=>{const root=%s,el=root.querySelector(%q),r=el.getBoundingClientRect(),f=root.defaultView?.frameElement,b=f?.getBoundingClientRect(),dx=(b?.x||0)+(f?.clientLeft||0),dy=(b?.y||0)+(f?.clientTop||0)
 let best=1e9,hit=[]
 for(let y=Math.floor((dy+r.top)/16);y<(dy+r.bottom)/16;y++)for(let x=Math.floor((dx+r.left)/8);x<(dx+r.right)/8;x++){
 const X=x*8+4,Y=y*16+8,dist=Math.hypot(X-dx-r.x-r.width/2,Y-dy-r.y-r.height/2)
 if(f&&document.elementFromPoint(X,Y)!==f)continue
 if(el.contains(root.elementFromPoint(X-dx,Y-dy))&&dist<best){best=dist;hit=[x,y+1]}}
 return JSON.stringify(hit)})()`, root, sel)
		var pt []int
		if json.Unmarshal([]byte(eval(script)), &pt) != nil || len(pt) != 2 {
			t.Fatal("no hit", sel, eval("document.body.innerText.slice(-200)"))
		}
		t.Log("click", sel, pt)
		for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, cmd := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: a, X: pt[0], Y: pt[1]})
			frame(cmd)
		}
	}
	wait("document.querySelector('.cm-more-btn')")
	time.Sleep(2800 * time.Millisecond)
	if eval("!!document.querySelector('.alp-wrap .later')") == "true" {
		click("document", ".alp-wrap .later")
	}
	for i, title := range []string{"躲避52D", "草饲高塔", "恶魔轮盘", "SHIP IT! 弹球"} {
		sel := fmt.Sprintf("button[title=%q]", title)
		if eval(fmt.Sprintf("!!document.querySelector(%q)?.closest('.cm-more-menu')", sel)) == "true" {
			click("document", ".cm-more-btn")
		}
		click("document", sel)
		switch i {
		case 0:
			root := "document.querySelector('.dodge52-window iframe').contentDocument"
			wait(root + ".querySelectorAll('#grid button').length===81")
			click(root, "#grid button")
			wait(root + ".querySelector('#grid button.flag')")
			click(root, "#reset")
			wait("!" + root + ".querySelector('#grid button.flag')")
			click(root, "#level")
			click(root, ".jh-options [data-index='1']")
			wait(root + ".querySelectorAll('#grid button').length===256")
			click(root, "#exit")
			wait("!document.querySelector('.dodge52-window[open]')")
		case 1:
			root := "document.querySelector('dialog[aria-label=草饲高塔] > div').shadowRoot"
			click(root, "[data-act=roles]")
			click(root, "[data-act=role][data-i='1']")
			wait(root + ".querySelector('[data-act=role][data-i=\"1\"][aria-pressed=true]')")
			click(root, "[data-act=backView]")
			wait(root + ".querySelector('[data-act=roles]')")
			click(root, "[data-act=close]")
			wait("!document.querySelector('dialog[aria-label=草饲高塔][open]')")
		case 2:
			click("document", ".roulette-nav button")
			wait("document.querySelector('[data-roulette-page=ranks]')")
			click("document", ".roulette-nav button")
			wait("document.querySelector('[data-roulette-page=lobby]')")
			click("document", ".roulette-window [aria-label=关闭]")
			wait("!document.querySelector('.roulette-window[open]')")
		case 3:
			root := "document.querySelector('.ship-it-window iframe').contentDocument"
			wait(root + ".defaultView.__pin?.game.state.phase==='attract'")
			click(root, "#help-open")
			wait(root + ".querySelector('dialog[open]')")
			click(root, "#help button")
			wait("!" + root + ".querySelector('dialog[open]')")
			click("document", ".ship-it-window header button")
			wait("!document.querySelector('.ship-it-window')")
		}
	}
}
