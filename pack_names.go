package main

import "strings"

// The built-in card packs have filenames but no entries in emoji-search.json.
var packLabels = map[string]string{
	"great": "太棒了", "thumbsup": "点赞", "yay": "好耶", "excited": "兴奋", "easy": "轻松", "cheers": "干杯", "eat_melon": "吃瓜", "love_it": "喜欢", "hug": "抱抱", "cry_punch": "哭拳", "kick": "踢", "stop": "停", "no_way": "不行", "refuse": "拒绝", "dodge": "闪躲", "fall_flat": "摔倒", "run": "快跑", "cry": "大哭", "hungry": "饿了", "struck": "被击中", "chained": "被绑", "crushed": "压扁", "take_cover": "掩护", "hide": "躲藏", "scheme": "谋划", "whistle": "吹口哨", "sneak": "潜行", "drunk": "喝醉", "sleep": "睡觉", "smug": "得意", "leek_slash": "割韭菜", "cross": "打叉", "tiptoe": "踮脚", "peek": "偷看", "toast": "敬酒", "feast": "大餐", "magic": "施法", "ignite": "点火", "offer": "献上", "freezing": "好冷", "jump_away": "跳开", "yummy": "好吃", "bottoms_up": "一口闷",
	"jueying": "绝影", "dilu": "的卢", "zhuahuang": "爪黄飞电", "chitu": "赤兔", "dawan": "大宛", "zixin": "紫骍", "wugu": "五谷丰登", "bingliang": "兵粮寸断", "shandian": "闪电", "sha": "杀", "shan": "闪", "tao": "桃", "taoyuan": "桃园结义", "lebu": "乐不思蜀", "jiu": "酒", "huosha": "火杀", "leisha": "雷杀", "tiesuo": "铁索连环", "huogong": "火攻", "wuzhong": "无中生有", "wuxie": "无懈可击", "shunshou": "顺手牵羊", "guohe": "过河拆桥", "nanman": "南蛮入侵", "wanjian": "万箭齐发", "juedou": "决斗", "jiedao": "借刀杀人", "bagua": "八卦阵", "baiyin": "白银狮子", "cixiong": "雌雄双股剑", "fangtian": "方天画戟", "guanshi": "贯石斧", "guding": "古锭刀", "hanbing": "寒冰剑", "hualiu": "骅骝", "muniu": "木牛流马", "qilin": "麒麟弓", "qinggang": "青釭剑", "qinglong": "青龙偃月刀", "renwang": "仁王盾", "tengjia": "藤甲", "zhangba": "丈八蛇矛", "zhuge": "诸葛连弩", "zhuque": "朱雀羽扇",
}

func packName(k string) string {
	pack, name, _ := strings.Cut(k, ":")
	if pack != "paiju" && pack != "paijuka" {
		return ""
	}
	if text := packLabels[name]; text != "" {
		return text
	}
	base, code, _ := strings.Cut(name, "_")
	code, _, _ = strings.Cut(code, "_")
	if len(code) < 2 || packLabels[base] == "" {
		return ""
	}
	suit := map[byte]string{'s': "♠", 'h': "♥", 'd': "♦", 'c': "♣"}[code[0]]
	return packLabels[base] + " " + suit + strings.ToUpper(code[1:])
}
