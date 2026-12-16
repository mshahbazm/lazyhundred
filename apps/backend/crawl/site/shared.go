package site

import "regexp"

// atsHost: a job site's own host is not the company's website (every Breezy board would be one employer).
var atsHost = regexp.MustCompile(`(^|\.)(breezy\.hr|workable\.com|lever\.co|greenhouse\.io|ashbyhq\.com|recruitee\.com|teamtailor\.com|smartrecruiters\.com|personio\.(com|de)|bamboohr\.com|applytojob\.com|jazz\.co|jazzhr\.com|zohorecruit\.[a-z.]+|manatal\.com|careers-page\.com|myworkdayjobs\.com|myworkday\.com|myworkdaysite\.com|icims\.com|jobvite\.com|taleo\.net|successfactors\.(com|eu)|oraclecloud\.com|ultipro\.com|paylocity\.com|adp\.com|dayforcehcm\.com|rippling\.com|dover\.com|gem\.com|pinpointhq\.com|join\.com|homerun\.co|welcomekit\.co|welcometothejungle\.com|hirehive\.com|freshteam\.com|jobylon\.com|softgarden\.io|hibob\.com|workday\.com|recruiterbox\.com|jobscore\.com|comeet\.(com|co)|kenoby\.com|gupy\.io|polymer\.co|trakstar\.com|isolvedhire\.com|clearcompany\.com|catsone\.com|hiringthing\.com|jobs\.net)$`)

// sharedHosts are hosts many companies share, matched with their subdomains. A
// site on one of these is never a company's website: a merge on it would fold
// every company there into one. (Hosting on the Public Suffix List's private
// part, like github.io or vercel.app, needs no entry: each site there is its
// own domain.)
var sharedHosts = map[string]bool{
	// link shorteners and link pages
	"bit.ly": true, "bitly.com": true, "lnkd.in": true, "t.co": true, "tinyurl.com": true, "goo.gl": true, "g.co": true, "ow.ly": true, "buff.ly": true, "rebrand.ly": true, "is.gd": true, "cutt.ly": true, "smrtr.io": true, "grnh.se": true,
	"shorturl.at": true, "rb.gy": true, "tiny.cc": true, "bit.do": true, "s.id": true, "t.ly": true, "short.io": true, "shorte.st": true, "v.gd": true, "qrco.de": true, "linktr.ee": true, "linkin.bio": true,
	"beacons.ai": true, "bio.link": true, "lnk.bio": true, "campsite.bio": true, "taplink.cc": true, "carrd.co": true, "about.me": true, "msha.ke": true, "hoo.be": true, "flow.page": true,
	// social, communities, code hosts
	"linkedin.com": true, "facebook.com": true, "fb.com": true, "fb.me": true, "instagram.com": true, "twitter.com": true, "x.com": true, "youtube.com": true, "youtu.be": true, "tiktok.com": true,
	"pinterest.com": true, "reddit.com": true, "snapchat.com": true, "threads.net": true, "mastodon.social": true, "discord.gg": true, "discord.com": true, "t.me": true, "telegram.me": true,
	"wa.me": true, "whatsapp.com": true, "vk.com": true, "ok.ru": true, "weibo.com": true, "xing.com": true, "behance.net": true, "dribbble.com": true, "github.com": true, "gitlab.com": true,
	"bitbucket.org": true, "medium.com": true, "substack.com": true, "tumblr.com": true, "quora.com": true, "meetup.com": true, "eventbrite.com": true, "slideshare.net": true,
	"vimeo.com": true, "twitch.tv": true, "producthunt.com": true, "news.ycombinator.com": true, "ycombinator.com": true, "workatastartup.com": true, "patreon.com": true,
	"ko-fi.com": true, "buymeacoffee.com": true, "gumroad.com": true, "onlyfans.com": true, "soundcloud.com": true, "apple.co": true,
	// company directories and reviews
	"crunchbase.com": true, "zoominfo.com": true, "dnb.com": true, "opencorporates.com": true, "companieshouse.gov.uk": true, "pitchbook.com": true,
	"cbinsights.com": true, "tracxn.com": true, "owler.com": true, "craft.co": true, "apollo.io": true, "rocketreach.co": true, "signalhire.com": true, "f6s.com": true, "g2.com": true,
	"capterra.com": true, "trustpilot.com": true, "clutch.co": true, "goodfirms.co": true, "sortlist.com": true, "yelp.com": true, "yellowpages.com": true, "bbb.org": true,
	"wikipedia.org": true, "wikidata.org": true, "wikimedia.org": true,
	// job boards and talent marketplaces
	"careerarc.com": true, "jobsohio.com": true, "jobs2careers.com": true, "careerone.com.au": true,
	"indeed.com": true, "glassdoor.com": true, "ziprecruiter.com": true, "monster.com": true, "careerbuilder.com": true, "simplyhired.com": true, "wellfound.com": true,
	"angel.co": true, "angellist.com": true, "otta.com": true, "talent.io": true, "hired.com": true, "dice.com": true, "rozee.pk": true, "mustakbil.com": true, "bayt.com": true,
	"naukri.com": true, "naukrigulf.com": true, "foundit.in": true, "shine.com": true, "stepstone.de": true, "stepstone.com": true, "totaljobs.com": true, "reed.co.uk": true,
	"cv-library.co.uk": true, "seek.com.au": true, "seek.co.nz": true, "jobstreet.com": true, "jobsdb.com": true, "builtin.com": true, "remoteok.com": true, "remoteok.io": true,
	"weworkremotely.com": true, "remote.co": true, "flexjobs.com": true, "himalayas.app": true, "workingnomads.com": true, "jobspresso.co": true,
	"upwork.com": true, "fiverr.com": true, "freelancer.com": true, "toptal.com": true, "guru.com": true, "peopleperhour.com": true, "arc.dev": true, "turing.com": true,
	"idealist.org": true, "jobteaser.com": true, "handshake.com": true, "joinhandshake.com": true, "simplify.jobs": true, "jobright.ai": true, "lensa.com": true, "jooble.org": true,
	"adzuna.com": true, "talent.com": true, "neuvoo.com": true, "careerjet.com": true, "jobrapido.com": true, "snagajob.com": true, "getwork.com": true, "trabajo.org": true,
	"infojobs.net": true, "computrabajo.com": true, "pracuj.pl": true, "xing.de": true, "karriere.at": true, "jobs.ch": true, "jobup.ch": true, "monster.de": true, "indeed.de": true,
	"glassdoor.co.uk": true, "indeed.co.uk": true, "jobindex.dk": true, "finn.no": true, "blocket.se": true, "arbetsformedlingen.se": true, "hh.ru": true, "workana.com": true,
	// app stores, marketplaces, shops
	"apps.apple.com": true, "itunes.apple.com": true, "play.google.com": true, "chrome.google.com": true, "chromewebstore.google.com": true, "marketplace.atlassian.com": true,
	"appsource.microsoft.com": true, "apps.microsoft.com": true, "azuremarketplace.microsoft.com": true, "aws.amazon.com": true, "marketplace.visualstudio.com": true,
	"apps.shopify.com": true, "wordpress.org": true, "npmjs.com": true, "pypi.org": true, "hub.docker.com": true, "huggingface.co": true, "etsy.com": true, "ebay.com": true,
	"alibaba.com": true, "aliexpress.com": true, "daraz.pk": true, "amzn.to": true, "a.co": true,
	// forms, documents, files, scheduling, mail
	"google.com": true, "forms.gle": true, "docs.google.com": true, "drive.google.com": true, "sites.google.com": true, "forms.office.com": true, "forms.microsoft.com": true,
	"office.com": true, "sharepoint.com": true, "onedrive.live.com": true, "1drv.ms": true, "live.com": true, "outlook.com": true, "gmail.com": true, "yahoo.com": true, "hotmail.com": true,
	"wetransfer.com": true, "box.net": true, "notion.so": true, "notion.site": true, "airtable.com": true, "typeform.com": true, "jotform.com": true,
	"surveymonkey.com": true, "tally.so": true, "calendly.com": true, "cal.com": true, "canva.site": true,
	"list-manage.com": true, "hs-sites.com": true, "careerpuck.com": true, "hubspotpagebuilder.com": true, "scribd.com": true, "issuu.com": true,
	// site builders and hosting not on the Public Suffix List (a site there shares the builder's domain)
	"wordpress.com": true, "wp.com": true, "squarespace.com": true, "wix.com": true, "wixsite.com": true, "weebly.com": true, "business.site": true, "godaddysites.com": true,
	"webnode.page": true, "webnode.com": true, "tilda.ws": true, "strikingly.com": true, "mystrikingly.com": true, "jimdosite.com": true, "jimdo.com": true, "glitch.me": true,
	"railway.app": true, "super.site": true, "site123.me": true, "yolasite.com": true, "webador.com": true, "ueniweb.com": true, "durable.co": true, "mozello.com": true,
	"cloudfront.net": true, "amazonaws.com": true, "azureedge.net": true, "akamaized.net": true, "googleusercontent.com": true, "googleapis.com": true, "blogspot.com": true,
	"blogger.com": true, "typepad.com": true, "livejournal.com": true, "ghost.io": true,
}
