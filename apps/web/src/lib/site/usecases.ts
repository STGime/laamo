// Use-case pages (/use-cases/<slug>): one page per thing a helper does,
// written for people searching for that task. Customer Finder, Morning
// Briefing, Weekend Scout and Receipt Keeper are ready-made helpers on the
// Shelf; the others are built from the same bricks. Same copy rules as
// copy.ts.
import type { Lang } from '#lib/i18n/index.svelte.ts';
import type { Stack } from './copy.ts';
import { TASK_USE_CASES } from './usecases-tasks.ts';

export interface UseCaseText {
	/** Short name in lists and links. */
	name: string;
	/** The page's headline, phrased like the search. */
	title: string;
	metaTitle: string;
	description: string;
	problem: string;
	how: string;
	stack: Stack;
	/** An example result as it lands in the Feed. */
	result: { title: string; lines: string[] };
	/** What you answer when you set it up. */
	questions: string[];
	notes: string[];
	/** Questions people ask about this task, with short answers. */
	faq?: { q: string; a: string }[];
}

export interface UseCase {
	slug: string;
	avatar: string;
	/** Not built yet: the page says Soon. */
	soon?: boolean;
	/** The public demo (/try) can run it without an account. */
	demo?: boolean;
	text: Record<Lang, UseCaseText>;
}

export const USE_CASES: UseCase[] = [
	{
		slug: 'customer-finder',
		avatar: '🧲',
		text: {
			en: {
				name: 'Customer Finder',
				title: 'Find new customers every week, without the busywork.',
				metaTitle: 'Find local customers every week · Laamo',
				description:
					'A helper that finds businesses who could use what you offer, reads their websites, keeps the good fits and drafts a first email for each. You send the ones you like.',
				problem:
					'Finding new customers means hours of searching maps and websites, copying addresses into a spreadsheet and writing the same email again and again.',
				how: 'Every Monday the Customer Finder looks for businesses of the kind you name, in your city, your region or whole countries. It reads their websites, keeps the ones that fit what you offer and writes a short first email for each. Nothing goes out on its own: you pick, you edit, you send from your own mailbox.',
				stack: [
					{ group: 'when', text: 'Every Monday at 8:00' },
					{ group: 'look', text: 'Find cafés in Leipzig' },
					{ group: 'do', text: 'Save new ones to my Leads list' },
					{ group: 'look', text: 'Read their websites' },
					{ group: 'think', text: 'Pull out email and phone' },
					{ group: 'think', text: 'Keep the ones without online booking' },
					{ group: 'ask', text: 'Let me pick' },
					{ group: 'think', text: 'Write a short first email' },
					{ group: 'ask', text: 'Check first' }
				],
				result: {
					title: 'Found 8 cafés in Leipzig',
					lines: [
						'Café Rosental: no online booking, email on the contact page',
						'Kaffeehaus Riquet: small website, phone only',
						'6 more to swipe through, with a draft for each'
					]
				},
				questions: [
					'What kind of businesses should I look for?',
					'Where should I look? A city, a region, countries or the EU.',
					'What do you offer them? (asked once, remembered for all helpers)'
				],
				notes: [
					'Every business lands in your Leads list, so nobody gets a second first email.',
					'First emails are drafts. Rules for cold emails differ by country; sending them from your own mailbox keeps you in charge.'
				]
			},
			de: {
				name: 'Kundenfinder',
				title: 'Jede Woche neue Kunden finden, ohne die Fleißarbeit.',
				metaTitle: 'Jede Woche lokale Kunden finden · Laamo',
				description:
					'Ein Helfer, der Betriebe findet, die dein Angebot brauchen könnten, ihre Websites liest, die passenden behält und für jeden eine erste E-Mail entwirft. Du schickst die, die dir gefallen.',
				problem:
					'Neue Kunden finden heißt: stundenlang Karten und Websites durchsuchen, Adressen in eine Tabelle kopieren und immer wieder dieselbe E-Mail schreiben.',
				how: 'Jeden Montag sucht der Kundenfinder Betriebe der Art, die du nennst, in deiner Stadt, deiner Region oder in ganzen Ländern. Er liest ihre Websites, behält die, die zu deinem Angebot passen, und schreibt für jeden eine kurze erste E-Mail. Nichts geht von allein raus: Du wählst aus, du änderst, du schickst aus deinem eigenen Postfach.',
				stack: [
					{ group: 'when', text: 'Jeden Montag um 8:00' },
					{ group: 'look', text: 'Cafés in Leipzig finden' },
					{ group: 'do', text: 'Neue in meiner Leads-Liste speichern' },
					{ group: 'look', text: 'Ihre Websites lesen' },
					{ group: 'think', text: 'E-Mail und Telefon herausziehen' },
					{ group: 'think', text: 'Die ohne Online-Buchung behalten' },
					{ group: 'ask', text: 'Lass mich wählen' },
					{ group: 'think', text: 'Eine kurze erste E-Mail schreiben' },
					{ group: 'ask', text: 'Erst prüfen' }
				],
				result: {
					title: '8 Cafés in Leipzig gefunden',
					lines: [
						'Café Rosental: keine Online-Buchung, E-Mail auf der Kontaktseite',
						'Kaffeehaus Riquet: kleine Website, nur Telefon',
						'6 weitere zum Durchwischen, mit einem Entwurf für jedes'
					]
				},
				questions: [
					'Nach welchen Betrieben soll ich suchen?',
					'Wo soll ich suchen? Eine Stadt, eine Region, Länder oder die EU.',
					'Was bietest du ihnen an? (einmal gefragt, für alle Helfer gemerkt)'
				],
				notes: [
					'Jeder Betrieb landet in deiner Leads-Liste, so bekommt niemand eine zweite erste E-Mail.',
					'Erste E-Mails sind Entwürfe. Die Regeln für Kaltakquise unterscheiden sich je nach Land; wenn du aus deinem eigenen Postfach schickst, behältst du die Kontrolle.'
				]
			}
		}
	},
	{
		slug: 'competitor-research',
		avatar: '👀',
		text: {
			en: {
				name: 'Competitor research',
				title: 'Keep an eye on your competitors, in five lines a week.',
				metaTitle: 'Weekly competitor research summary · Laamo',
				description:
					'A helper that searches what your competitors are up to every week, keeps price changes and new offers, and sends you a short summary in your chat.',
				problem:
					'You know you should watch your competitors, but checking their websites and the news every week never makes it onto the list.',
				how: 'Every Friday the helper searches the web for news about the competitors you name. It keeps what matters to you, like new prices, new offers or a new shop, sums it up in a few lines and posts it to your chat. Change what counts as important in plain words.',
				stack: [
					{ group: 'when', text: 'Every Friday at 9:00' },
					{ group: 'look', text: 'Search news about my competitors' },
					{ group: 'think', text: 'Keep price changes and new offers' },
					{ group: 'think', text: 'Sum it up in 5 lines' },
					{ group: 'do', text: 'Post it to my chat' }
				],
				result: {
					title: 'Your competitors this week',
					lines: [
						'Bike Hub Leipzig lowered service prices by 10% until March.',
						'Radwerk opened a second shop in Plagwitz.',
						'Nothing new from the other three.'
					]
				},
				questions: [
					'Which competitors should I watch?',
					'What counts as important? (e.g. prices, new offers)',
					'Where should I tell you?'
				],
				notes: [
					'Built from bricks you can change: search more often, keep more, or save every find to a list.'
				]
			},
			de: {
				name: 'Mitbewerber-Recherche',
				title: 'Behalte deine Mitbewerber im Blick, in fünf Zeilen pro Woche.',
				metaTitle: 'Wöchentliche Mitbewerber-Recherche · Laamo',
				description:
					'Ein Helfer, der jede Woche sucht, was deine Mitbewerber vorhaben, Preisänderungen und neue Angebote behält und dir eine kurze Zusammenfassung in deinen Chat schickt.',
				problem:
					'Du weißt, dass du deine Mitbewerber beobachten solltest, aber jede Woche ihre Websites und die Nachrichten durchzusehen, schafft es nie auf die Liste.',
				how: 'Jeden Freitag sucht der Helfer im Web nach Neuigkeiten zu den Mitbewerbern, die du nennst. Er behält, was für dich zählt, etwa neue Preise, neue Angebote oder ein neues Geschäft, fasst es in wenigen Zeilen zusammen und postet es in deinen Chat. Was wichtig ist, legst du in einfachen Worten fest.',
				stack: [
					{ group: 'when', text: 'Jeden Freitag um 9:00' },
					{ group: 'look', text: 'Neuigkeiten zu meinen Mitbewerbern suchen' },
					{ group: 'think', text: 'Preisänderungen und neue Angebote behalten' },
					{ group: 'think', text: 'In 5 Zeilen zusammenfassen' },
					{ group: 'do', text: 'In meinen Chat posten' }
				],
				result: {
					title: 'Deine Mitbewerber diese Woche',
					lines: [
						'Bike Hub Leipzig senkt die Service-Preise bis März um 10 %.',
						'Radwerk hat ein zweites Geschäft in Plagwitz eröffnet.',
						'Von den anderen drei nichts Neues.'
					]
				},
				questions: [
					'Welche Mitbewerber soll ich beobachten?',
					'Was ist wichtig? (z. B. Preise, neue Angebote)',
					'Wo soll ich dir Bescheid geben?'
				],
				notes: [
					'Aus Bausteinen gebaut, die du ändern kannst: öfter suchen, mehr behalten oder jeden Fund in einer Liste speichern.'
				]
			}
		}
	},
	{
		slug: 'morning-briefing',
		avatar: '📰',
		demo: true,
		text: {
			en: {
				name: 'Morning Briefing',
				title: 'The news that matters for your business, every morning.',
				metaTitle: 'Daily local news summary for your business · Laamo',
				description:
					'A helper that reads the local news every weekday, keeps the 5 stories that matter for your business and sends you a short summary in your chat at 7:30.',
				problem:
					'There is too much news to read and most of it has nothing to do with your business. The few stories that do are easy to miss.',
				how: 'Every weekday at 7:30 the Morning Briefing searches the news from the last day for your kind of business in your city. It keeps the 5 stories that matter most, sums them up in a few lines and posts them to your chat, with links if you want to read more.',
				stack: [
					{ group: 'when', text: 'Every weekday at 7:30' },
					{ group: 'look', text: 'Search the news for bakeries in Leipzig' },
					{ group: 'think', text: 'Keep the 5 that matter' },
					{ group: 'think', text: 'Sum them up in 5 lines' },
					{ group: 'do', text: 'Post it to my team chat' }
				],
				result: {
					title: 'Your morning briefing',
					lines: [
						'The city plans a new market hall in the west of Leipzig.',
						'Flour prices are expected to stay flat this spring.',
						'3 more stories, with links'
					]
				},
				questions: [
					'What kind of business do you have? (remembered)',
					'Which city? (remembered)',
					'Where should I tell you?'
				],
				notes: ['Try it now without an account: pick Morning Briefing on the demo page.']
			},
			de: {
				name: 'Morgen-Briefing',
				title: 'Die Nachrichten, die für dein Geschäft zählen, jeden Morgen.',
				metaTitle: 'Tägliche lokale Nachrichten für dein Geschäft · Laamo',
				description:
					'Ein Helfer, der jeden Werktag die lokalen Nachrichten liest, die 5 wichtigsten für dein Geschäft behält und dir um 7:30 eine kurze Zusammenfassung in deinen Chat schickt.',
				problem:
					'Es gibt zu viele Nachrichten, und die meisten haben nichts mit deinem Geschäft zu tun. Die wenigen, die es betreffen, gehen leicht unter.',
				how: 'Jeden Werktag um 7:30 sucht das Morgen-Briefing die Nachrichten des letzten Tages zu deiner Branche in deiner Stadt. Es behält die 5 wichtigsten, fasst sie in wenigen Zeilen zusammen und postet sie in deinen Chat, mit Links, wenn du mehr lesen willst.',
				stack: [
					{ group: 'when', text: 'Jeden Werktag um 7:30' },
					{ group: 'look', text: 'Nachrichten zu Bäckereien in Leipzig suchen' },
					{ group: 'think', text: 'Die 5 wichtigsten behalten' },
					{ group: 'think', text: 'In 5 Zeilen zusammenfassen' },
					{ group: 'do', text: 'In meinen Team-Chat posten' }
				],
				result: {
					title: 'Dein Morgen-Briefing',
					lines: [
						'Die Stadt plant eine neue Markthalle im Leipziger Westen.',
						'Die Mehlpreise sollen im Frühjahr stabil bleiben.',
						'3 weitere Meldungen, mit Links'
					]
				},
				questions: [
					'Was für ein Geschäft hast du? (wird gemerkt)',
					'Welche Stadt? (wird gemerkt)',
					'Wo soll ich dir Bescheid geben?'
				],
				notes: ['Probier es jetzt ohne Konto aus: Wähle das Morgen-Briefing auf der Demo-Seite.']
			}
		}
	},
	{
		slug: 'inbox-helper',
		avatar: '📥',
		text: {
			en: {
				name: 'Inbox Helper',
				title: 'Forward an email, get what is in it: what to do, the dates, the amounts.',
				metaTitle: 'Have emails and their attachments read for you · Laamo',
				description:
					'Give a helper its own email address and forward mail to it. It reads the email and its attachments (PDF, Word, Excel, pictures), tells you what matters and keeps the important ones in a list.',
				problem:
					'The email says "see attached". The attachment is nine pages, and the three dates you need are somewhere on page two. Reading it takes the time you do not have today.',
				how: 'The Inbox Helper gets its own email address. Forward mail to it, or set a forwarding rule in your mail app. It reads the email and what is attached, sums it up and pulls out what you have to do, the dates, the amounts and who to contact. The card in your Feed offers to keep it in your list of important emails. You can limit it to emails from certain senders.',
				stack: [
					{ group: 'when', text: 'When an email arrives' },
					{ group: 'look', text: "Read the email's pictures too" },
					{ group: 'think', text: 'Sum it up' },
					{ group: 'think', text: 'Pull out to-dos, dates, amounts and contacts' },
					{ group: 'ask', text: 'Check with me first' },
					{ group: 'do', text: 'Save to my list Important emails' }
				],
				result: {
					title: 'Minutes of the parents’ meeting',
					lines: [
						'To do: register for the media evening by 9 December.',
						'Dates: 30.11. 19:00 parents’ get-together · 14.01. from 16:00 open day',
						'Amounts: about 120 € still missing for the fruit project'
					]
				},
				questions: [],
				notes: [
					'The helper reads only the emails you forward to its own address. It never gets access to your mailbox.',
					'It reads PDFs that contain text, Word, Excel and PowerPoint files, and pictures. A PDF that is only a scan is not read yet.'
				]
			},
			de: {
				name: 'Postfach-Helfer',
				title: 'Leite eine E-Mail weiter und erfahre, was drinsteht: Aufgaben, Termine, Beträge.',
				metaTitle: 'E-Mails und ihre Anhänge lesen lassen · Laamo',
				description:
					'Gib einem Helfer eine eigene E-Mail-Adresse und leite Mails dorthin weiter. Er liest die E-Mail und ihre Anhänge (PDF, Word, Excel, Bilder), sagt dir, was wichtig ist, und hebt die wichtigen in einer Liste auf.',
				problem:
					'In der E-Mail steht „siehe Anhang“. Der Anhang hat neun Seiten, und die drei Termine, die du brauchst, stehen irgendwo auf Seite zwei. Das zu lesen kostet die Zeit, die du heute nicht hast.',
				how: 'Der Postfach-Helfer bekommt eine eigene E-Mail-Adresse. Leite Mails dorthin weiter oder richte in deinem Mailprogramm eine Weiterleitung ein. Er liest die E-Mail und ihre Anhänge, fasst sie zusammen und zieht heraus, was du tun musst, welche Termine und Beträge drinstehen und an wen du dich wenden kannst. Die Karte in deinem Feed bietet an, sie in deiner Liste wichtiger E-Mails aufzuheben. Du kannst ihn auf bestimmte Absender beschränken.',
				stack: [
					{ group: 'when', text: 'Wenn eine E-Mail ankommt' },
					{ group: 'look', text: 'Auch die Bilder der E-Mail lesen' },
					{ group: 'think', text: 'Zusammenfassen' },
					{ group: 'think', text: 'Aufgaben, Termine, Beträge und Kontakte herausziehen' },
					{ group: 'ask', text: 'Erst mit mir abklären' },
					{ group: 'do', text: 'In meiner Liste Wichtige E-Mails speichern' }
				],
				result: {
					title: 'Protokoll der Elternversammlung',
					lines: [
						'Zu tun: bis 9. Dezember für den Medienabend anmelden.',
						'Termine: 30.11. 19:00 Elternstammtisch · 14.01. ab 16:00 Tag der offenen Tür',
						'Beträge: fürs Obstprojekt fehlen noch ca. 120 €'
					]
				},
				questions: [],
				notes: [
					'Der Helfer liest nur die E-Mails, die du an seine eigene Adresse weiterleitest. Auf dein Postfach hat er keinen Zugriff.',
					'Er liest PDFs mit Text, Word-, Excel- und PowerPoint-Dateien und Bilder. Ein PDF, das nur ein Scan ist, liest er noch nicht.'
				]
			}
		}
	},
	{
		slug: 'receipt-keeper',
		avatar: '🧾',
		text: {
			en: {
				name: 'Receipt Keeper',
				title: 'Photograph a receipt, get it into a list for your bookkeeping.',
				metaTitle: 'Scan receipts with your phone and export them as CSV · Laamo',
				description:
					'Take a photo of a receipt, or email it to your helper. It reads the vendor, date, total and VAT, you check them, and they land in a list you can download as a spreadsheet, with the photos.',
				problem:
					'Receipts pile up in a wallet, a glove box and a drawer. At the end of the quarter someone types them into a spreadsheet, one by one, and half of the thermal paper has faded.',
				how: 'Open the helper on your phone and tap Take a photo. It reads what is printed on the receipt and pulls out the vendor, the date, the total, the VAT rate and amount and the receipt number. You see the photo next to the details and correct anything it misread. Then it becomes a row in your Receipts list. A long receipt can be taken in several photos, which are read as one.',
				stack: [
					{ group: 'when', text: 'When I take a photo or email one' },
					{ group: 'look', text: 'Read the photos' },
					{ group: 'think', text: 'Pull out vendor, date, total and VAT' },
					{ group: 'ask', text: 'Check first' },
					{ group: 'do', text: 'Save to my Receipts list' }
				],
				result: {
					title: 'Receipt from a hardware store',
					lines: [
						'Date 20.11.2026 · Total 7.80 EUR',
						'VAT 19 %: 1.25 · Receipt no. 06404 20 2747 0920',
						'Approve · Edit · Skip'
					]
				},
				questions: ['None. Add the helper and take your first photo.'],
				notes: [
					'An amount is only kept when its digits are on the receipt. If the helper can’t read one, the field stays empty for you to fill in.',
					'Small print reads best close up. For a long receipt, take two or three photos from top to bottom.',
					'The list downloads as a CSV file, or as a ZIP file with every photo, named to match its row. Laamo collects and prepares your receipts; the legal archive stays with you or your accounting software.',
					'Receipts as PDF files are not read yet. Photos and pictures are.'
				]
			},
			de: {
				name: 'Belegsammler',
				title: 'Beleg fotografieren, in einer Liste für die Buchhaltung haben.',
				metaTitle: 'Belege mit dem Handy scannen und als CSV exportieren · Laamo',
				description:
					'Fotografiere einen Beleg oder maile ihn deinem Helfer. Er liest Händler, Datum, Summe und MwSt., du prüfst sie, und sie landen in einer Liste, die du als Tabelle herunterladen kannst, samt Fotos.',
				problem:
					'Belege sammeln sich im Portemonnaie, im Handschuhfach und in einer Schublade. Am Quartalsende tippt jemand sie einzeln in eine Tabelle, und die Hälfte des Thermopapiers ist verblasst.',
				how: 'Öffne den Helfer am Handy und tippe auf „Foto aufnehmen“. Er liest, was auf dem Beleg steht, und zieht Händler, Datum, Summe, MwSt.-Satz und -Betrag sowie die Belegnummer heraus. Du siehst das Foto neben den Angaben und korrigierst, was er falsch gelesen hat. Dann wird daraus eine Zeile in deiner Belege-Liste. Einen langen Beleg kannst du in mehreren Fotos aufnehmen, die als eins gelesen werden.',
				stack: [
					{ group: 'when', text: 'Wenn ich ein Foto aufnehme oder maile' },
					{ group: 'look', text: 'Die Fotos lesen' },
					{ group: 'think', text: 'Händler, Datum, Summe und MwSt. herausziehen' },
					{ group: 'ask', text: 'Erst prüfen' },
					{ group: 'do', text: 'In meiner Belege-Liste speichern' }
				],
				result: {
					title: 'Beleg aus dem Baumarkt',
					lines: [
						'Datum 20.11.2026 · Summe 7,80 EUR',
						'MwSt. 19 %: 1,25 · Beleg-Nr. 06404 20 2747 0920',
						'Freigeben · Ändern · Überspringen'
					]
				},
				questions: ['Keine. Füg den Helfer hinzu und mach dein erstes Foto.'],
				notes: [
					'Ein Betrag wird nur übernommen, wenn seine Ziffern auf dem Beleg stehen. Kann der Helfer einen nicht lesen, bleibt das Feld leer, und du trägst ihn ein.',
					'Kleine Schrift liest sich am besten aus der Nähe. Nimm einen langen Beleg in zwei oder drei Fotos auf, von oben nach unten.',
					'Die Liste lädst du als CSV-Datei herunter oder als ZIP-Datei mit allen Fotos, passend zur Zeile benannt. Laamo sammelt deine Belege und bereitet sie vor; das rechtssichere Archiv bleibt bei dir oder deiner Buchhaltungssoftware.',
					'Belege als PDF-Datei werden noch nicht gelesen. Fotos und Bilder schon.'
				]
			}
		}
	},
	{
		slug: 'social-poster',
		avatar: '📣',
		text: {
			en: {
				name: 'Social Poster',
				title: 'Social posts for your business, written and posted for you.',
				metaTitle: 'Write and publish social media posts for your business · Laamo',
				description:
					'A helper that writes a post about your business every week, makes a picture for it and, after your OK, publishes it to your social accounts with Posta.',
				problem:
					'Posting regularly keeps your business visible, but finding a topic, writing the text and making a picture eats an evening every week.',
				how: 'Every Monday morning the Social Poster writes a short post and makes a picture for it. You check the post in your Feed and change what you like. After your OK, Posta publishes it to the social accounts you picked. Give it several topics and they take turns, one each week. It knows what it posted before and does not repeat itself.',
				stack: [
					{ group: 'when', text: 'Every Monday at 8:00' },
					{ group: 'think', text: 'Write a post about my topic' },
					{ group: 'think', text: 'Draw a picture for it' },
					{ group: 'ask', text: 'Check first' },
					{ group: 'do', text: 'Post to my social accounts' }
				],
				result: {
					title: 'A post is ready for you to check',
					lines: [
						'"Spring is here, and so is our rhubarb cake. Fresh from Thursday, while it lasts. #Leipzig #bakery"',
						'With a picture. Approve, edit or skip.'
					]
				},
				questions: [
					'What is your business about? (remembered)',
					'What should the posts be about? (several topics take turns)',
					'Which social accounts?'
				],
				notes: [
					'Posting runs on Posta, a service of our own company. You switch it on in Laamo and connect your social accounts there.',
					'Nothing goes out before you have checked it. You can change the day, the time and the bricks afterwards, for example to post at a set time.'
				]
			},
			de: {
				name: 'Social-Poster',
				title: 'Social-Media-Beiträge für dein Geschäft, geschrieben und gepostet.',
				metaTitle: 'Social-Media-Beiträge für dein Geschäft schreiben und posten · Laamo',
				description:
					'Ein Helfer, der jede Woche einen Beitrag über dein Geschäft schreibt, ein Bild dazu macht und ihn nach deinem OK mit Posta auf deinen Social-Media-Konten veröffentlicht.',
				problem:
					'Regelmäßig posten hält dein Geschäft sichtbar, aber Thema finden, Text schreiben und Bild machen kostet jede Woche einen Abend.',
				how: 'Jeden Montagmorgen schreibt der Social-Poster einen kurzen Beitrag und macht ein Bild dazu. Du prüfst den Beitrag in deinem Feed und änderst, was du willst. Nach deinem OK veröffentlicht Posta ihn auf den Konten, die du gewählt hast. Gib ihm mehrere Themen, dann wechseln sie sich ab, jede Woche eins. Er weiß, was er schon gepostet hat, und wiederholt sich nicht.',
				stack: [
					{ group: 'when', text: 'Jeden Montag um 8:00' },
					{ group: 'think', text: 'Einen Beitrag zu meinem Thema schreiben' },
					{ group: 'think', text: 'Ein Bild dazu zeichnen' },
					{ group: 'ask', text: 'Erst prüfen' },
					{ group: 'do', text: 'Auf meinen Social-Media-Konten posten' }
				],
				result: {
					title: 'Ein Beitrag wartet auf dich',
					lines: [
						'„Der Frühling ist da, und unser Rhabarberkuchen auch. Frisch ab Donnerstag, solange er reicht. #Leipzig #Bäckerei"',
						'Mit Bild. Freigeben, ändern oder überspringen.'
					]
				},
				questions: [
					'Worum geht es in deinem Geschäft? (wird gemerkt)',
					'Worum sollen die Beiträge gehen? (mehrere Themen wechseln sich ab)',
					'Welche Social-Media-Konten?'
				],
				notes: [
					'Das Posten läuft über Posta, einen Dienst unserer eigenen Firma. Du schaltest es in Laamo ein und verbindest dort deine Social-Media-Konten.',
					'Nichts geht raus, bevor du es geprüft hast. Tag, Uhrzeit und Bausteine kannst du danach ändern, zum Beispiel, um zu einer festen Zeit zu posten.'
				]
			}
		}
	},
	{
		slug: 'weekend-scout',
		avatar: '🎟️',
		demo: true,
		text: {
			en: {
				name: 'Weekend Scout',
				title: 'Things to do in your city this weekend, picked for you.',
				metaTitle: 'Things to do in your city this weekend · Laamo',
				description:
					'A helper that searches events in your city every Thursday evening. Swipe to keep the ones you like.',
				problem:
					'The good concerts, markets and openings are spread over a dozen websites, and you hear about them on Monday.',
				how: 'Every Thursday at 18:00 the Weekend Scout searches what is on in your city this weekend, keeps the events that fit what you like and shows them as cards. Swipe right to keep, left to skip. It learns from your swipes.',
				stack: [
					{ group: 'when', text: 'Every Thursday at 18:00' },
					{ group: 'look', text: 'Search events in Leipzig this weekend' },
					{ group: 'think', text: 'Keep concerts, markets and food' },
					{ group: 'ask', text: 'Let me pick' }
				],
				result: {
					title: '9 things to do this weekend',
					lines: [
						'Saturday: spring market at Lindenauer Markt',
						'Sunday: jazz brunch in Plagwitz',
						'7 more to swipe through'
					]
				},
				questions: ['Which city? (remembered)'],
				notes: ['Try it now without an account: pick Weekend Scout on the demo page.']
			},
			de: {
				name: 'Wochenend-Scout',
				title: 'Was am Wochenende in deiner Stadt los ist, für dich ausgesucht.',
				metaTitle: 'Was am Wochenende in deiner Stadt los ist · Laamo',
				description:
					'Ein Helfer, der jeden Donnerstagabend Veranstaltungen in deiner Stadt sucht. Wisch, um die zu behalten, die dir gefallen.',
				problem:
					'Die guten Konzerte, Märkte und Eröffnungen sind über ein Dutzend Websites verteilt, und du hörst am Montag davon.',
				how: 'Jeden Donnerstag um 18:00 sucht der Wochenend-Scout, was am Wochenende in deiner Stadt los ist, behält die Veranstaltungen, die zu dir passen, und zeigt sie als Karten. Nach rechts wischen behält, nach links überspringt. Er lernt aus deinen Wischern.',
				stack: [
					{ group: 'when', text: 'Jeden Donnerstag um 18:00' },
					{ group: 'look', text: 'Veranstaltungen in Leipzig am Wochenende suchen' },
					{ group: 'think', text: 'Konzerte, Märkte und Essen behalten' },
					{ group: 'ask', text: 'Lass mich wählen' }
				],
				result: {
					title: '9 Ideen fürs Wochenende',
					lines: [
						'Samstag: Frühlingsmarkt am Lindenauer Markt',
						'Sonntag: Jazz-Brunch in Plagwitz',
						'7 weitere zum Durchwischen'
					]
				},
				questions: ['Welche Stadt? (wird gemerkt)'],
				notes: ['Probier es jetzt ohne Konto aus: Wähle den Wochenend-Scout auf der Demo-Seite.']
			}
		}
	},
	{
		slug: 'pizza-finder',
		avatar: '🍕',
		text: {
			en: {
				name: 'Pizza Finder',
				title: 'The cheapest pizza near you, with prices from the menus.',
				metaTitle: 'Find the cheapest pizza near you · Laamo',
				description:
					'A helper that searches the menus of pizza places around you and lists the cheapest ones it finds for the pizza you name, with the price.',
				problem:
					'You want a Margherita tonight, and the prices are hidden in a dozen menus, each on its own website.',
				how: 'You tap Go and say which pizza you want. The Pizza Finder searches the menus around you, reads them, pulls out the price of that pizza and shows the cheapest ones first, each with a link to the menu.',
				stack: [
					{ group: 'when', text: 'When I tap Go and say which pizza' },
					{ group: 'look', text: 'Search the menus in Leipzig Plagwitz' },
					{ group: 'look', text: 'Read each menu' },
					{ group: 'think', text: 'Pull out the price of my pizza' },
					{ group: 'think', text: 'Keep the cheapest' }
				],
				result: {
					title: '5 places with Pizza Salami',
					lines: [
						'€7.50 at a pizzeria on Karl-Heine-Straße',
						'€8.00 two streets further',
						'3 more, each with a link to the menu'
					]
				},
				questions: ['Where are you? Town and part of town.'],
				notes: [
					'It only knows prices that stand on a website. A menu that is only a photo or a PDF scan is not read.',
					'Menus on the web can be out of date. The link takes you to the page, so you can check before you order.'
				]
			},
			de: {
				name: 'Pizza-Finder',
				title: 'Die günstigste Pizza in deiner Nähe, mit Preisen aus den Speisekarten.',
				metaTitle: 'Die günstigste Pizza in deiner Nähe finden · Laamo',
				description:
					'Ein Helfer, der die Speisekarten der Pizzerien um dich herum durchsucht und für deine Pizza die günstigsten auflistet, die er findet, mit Preis.',
				problem:
					'Du willst heute Abend eine Margherita, und die Preise stehen in einem Dutzend Speisekarten, jede auf einer anderen Website.',
				how: 'Du tippst auf Los und sagst, welche Pizza du willst. Der Pizza-Finder sucht die Speisekarten in deiner Nähe, liest sie, holt den Preis dieser Pizza heraus und zeigt die günstigsten zuerst, jede mit Link zur Speisekarte.',
				stack: [
					{ group: 'when', text: 'Wenn ich auf Los tippe und sage, welche Pizza' },
					{ group: 'look', text: 'Speisekarten in Leipzig Plagwitz suchen' },
					{ group: 'look', text: 'Jede Speisekarte lesen' },
					{ group: 'think', text: 'Den Preis meiner Pizza herausholen' },
					{ group: 'think', text: 'Die günstigsten behalten' }
				],
				result: {
					title: '5 Läden mit Pizza Salami',
					lines: [
						'7,50 € in einer Pizzeria an der Karl-Heine-Straße',
						'8,00 € zwei Straßen weiter',
						'3 weitere, jede mit Link zur Speisekarte'
					]
				},
				questions: ['Wo bist du? Ort und Stadtteil.'],
				notes: [
					'Er kennt nur Preise, die auf einer Website stehen. Eine Speisekarte, die nur ein Foto oder ein PDF-Scan ist, wird nicht gelesen.',
					'Speisekarten im Netz können veraltet sein. Der Link führt zur Seite, damit du vor dem Bestellen nachsehen kannst.'
				]
			}
		}
	},
	{
		slug: 'mail-report-check',
		avatar: '🛡️',
		text: {
			en: {
				name: 'Mail Report Checker',
				title: 'Your DMARC reports, read for you. You hear about it only when something failed.',
				metaTitle: 'Read DMARC reports automatically · Laamo',
				description:
					'A helper that reads the DMARC reports mail providers send about your domain, saves each one to a list with its result and tells you only when emails failed the check.',
				problem:
					'Mail providers send you a report every day about the email sent in your name. They arrive as zipped XML files nobody opens, so a real problem with your email goes unnoticed for weeks.',
				how: 'You forward the reports to the helper, by hand or with a forwarding rule. It opens the attached file, reads how many emails passed and failed SPF and DKIM and from which servers, and saves the result to a list: all good, a minor problem, or a problem. Only a failed report lands in your Feed, with a short summary of what went wrong.',
				stack: [
					{ group: 'when', text: 'When a report is emailed to this helper' },
					{ group: 'think', text: 'Pull out the result, the sender and the numbers' },
					{ group: 'do', text: 'Save it to the list “Mail reports”' },
					{ group: 'think', text: 'Keep only reports with a problem' },
					{ group: 'think', text: 'Sum up what failed' }
				],
				result: {
					title: 'A problem in a mail report',
					lines: [
						'12 of 240 emails failed DKIM, all from one server of your newsletter tool',
						'Saved to “Mail reports”. The reports that were all good are there too.'
					]
				},
				questions: [],
				notes: [
					'It reads the report files as they come: .xml, .zip and .gz.',
					'It tells you what failed and where. Fixing the DNS records of your domain stays with you.'
				]
			},
			de: {
				name: 'Mail-Report-Prüfer',
				title:
					'Deine DMARC-Reports, für dich gelesen. Du hörst nur davon, wenn etwas durchgefallen ist.',
				metaTitle: 'DMARC-Reports automatisch lesen · Laamo',
				description:
					'Ein Helfer, der die DMARC-Reports liest, die Mail-Anbieter zu deiner Domain schicken, jeden mit Ergebnis in einer Liste speichert und sich nur meldet, wenn E-Mails durchgefallen sind.',
				problem:
					'Mail-Anbieter schicken dir jeden Tag einen Report über die E-Mails, die in deinem Namen verschickt wurden. Sie kommen als gezippte XML-Dateien, die niemand öffnet. So bleibt ein echtes Problem mit deinen E-Mails wochenlang unbemerkt.',
				how: 'Du leitest die Reports an den Helfer weiter, von Hand oder mit einer Weiterleitungsregel. Er öffnet die angehängte Datei, liest, wie viele E-Mails SPF und DKIM bestanden haben und von welchen Servern sie kamen, und speichert das Ergebnis in einer Liste: alles gut, kleines Problem oder Problem. Nur ein durchgefallener Report landet in deinem Feed, mit einer kurzen Zusammenfassung, was schiefging.',
				stack: [
					{ group: 'when', text: 'Wenn ein Report an diesen Helfer gemailt wird' },
					{ group: 'think', text: 'Ergebnis, Absender und Zahlen herausholen' },
					{ group: 'do', text: 'In der Liste „Mail-Reports“ speichern' },
					{ group: 'think', text: 'Nur Reports mit Problem behalten' },
					{ group: 'think', text: 'Zusammenfassen, was durchgefallen ist' }
				],
				result: {
					title: 'Ein Problem in einem Mail-Report',
					lines: [
						'12 von 240 E-Mails sind bei DKIM durchgefallen, alle von einem Server deines Newsletter-Tools',
						'In „Mail-Reports“ gespeichert. Die Reports, bei denen alles gut war, stehen dort auch.'
					]
				},
				questions: [],
				notes: [
					'Er liest die Report-Dateien so, wie sie kommen: .xml, .zip und .gz.',
					'Er sagt dir, was durchgefallen ist und wo. Die DNS-Einträge deiner Domain zu ändern, bleibt bei dir.'
				]
			}
		}
	},
	{
		slug: 'shopping-list',
		avatar: '🛒',
		text: {
			en: {
				name: 'Shopping List',
				title: 'Email a recipe, get a shopping list you tick off in the shop.',
				metaTitle: 'Turn a recipe into a shopping list · Laamo',
				description:
					'A helper that reads a recipe you email it, as text, a photo or a file, pulls out the ingredients and puts them on a checklist you tick off while shopping.',
				problem:
					'Someone sends you a recipe, and in the shop you scroll through a long message looking for what to buy, between the greetings and the cooking steps.',
				how: 'You forward the recipe to the helper. It reads the email, its pictures and its files, and pulls out the ingredients with their amounts, without the cooking steps and without what the sender says you already have. It shows you the list first. After your OK every ingredient is an item on your “Shopping” checklist, which you tick off in the shop. What is on the list already is not added twice.',
				stack: [
					{ group: 'when', text: 'When a recipe is emailed to this helper' },
					{ group: 'look', text: 'Read the pictures and files too' },
					{ group: 'think', text: 'Pull out the title and the ingredients' },
					{ group: 'ask', text: 'Check first' },
					{ group: 'do', text: 'Save to the checklist “Shopping”' }
				],
				result: {
					title: 'Save to “Shopping”?',
					lines: [
						'Lasagne for 4: 500 g minced beef, 2 onions, 12 lasagne sheets, 600 ml milk …',
						'11 items, each one to tick off'
					]
				},
				questions: [],
				notes: [
					'The checklist is yours: add your own items, tick them off, and clear the ticked ones when you are home.',
					'A recipe that is only a scanned PDF is not read yet. A photo of the page works.'
				]
			},
			de: {
				name: 'Einkaufszettel',
				title: 'Rezept mailen, Einkaufszettel bekommen und im Laden abhaken.',
				metaTitle: 'Aus einem Rezept einen Einkaufszettel machen · Laamo',
				description:
					'Ein Helfer, der ein Rezept liest, das du ihm mailst, als Text, Foto oder Datei, die Zutaten herausholt und auf eine Checkliste setzt, die du beim Einkaufen abhakst.',
				problem:
					'Jemand schickt dir ein Rezept, und im Laden scrollst du durch eine lange Nachricht und suchst zwischen Grüßen und Zubereitung, was du kaufen musst.',
				how: 'Du leitest das Rezept an den Helfer weiter. Er liest die E-Mail, ihre Bilder und ihre Dateien und holt die Zutaten mit Mengen heraus, ohne die Zubereitung und ohne das, was du laut Absender schon hast. Er zeigt dir die Liste zuerst. Nach deinem OK steht jede Zutat als Punkt auf deiner Checkliste „Einkauf“, die du im Laden abhakst. Was schon auf der Liste steht, kommt nicht doppelt dazu.',
				stack: [
					{ group: 'when', text: 'Wenn ein Rezept an diesen Helfer gemailt wird' },
					{ group: 'look', text: 'Auch Bilder und Dateien lesen' },
					{ group: 'think', text: 'Titel und Zutaten herausholen' },
					{ group: 'ask', text: 'Erst mit mir abklären' },
					{ group: 'do', text: 'In der Checkliste „Einkauf“ speichern' }
				],
				result: {
					title: 'In „Einkauf“ speichern?',
					lines: [
						'Lasagne für 4: 500 g Rinderhack, 2 Zwiebeln, 12 Lasagneplatten, 600 ml Milch …',
						'11 Punkte, jeder zum Abhaken'
					]
				},
				questions: [],
				notes: [
					'Die Checkliste gehört dir: Trag eigene Punkte ein, hake sie ab und entferne die abgehakten, wenn du zu Hause bist.',
					'Ein Rezept, das nur ein gescanntes PDF ist, wird noch nicht gelesen. Ein Foto der Seite geht.'
				]
			}
		}
	},
	{
		slug: 'calendar-helper',
		avatar: '📅',
		text: {
			en: {
				name: 'Calendar Helper',
				title: 'Forward the school email. Get the dates, and a reminder to buy the snacks.',
				metaTitle: 'Turn an email into calendar entries and reminders · Laamo',
				description:
					'A helper that reads an email you forward, proposes the calendar entries in it and reminders for what you have to buy or prepare before, and sends you the invites you choose.',
				problem:
					'The letter from school has three dates in it, a form to hand in, and one line saying every family should bring snacks. You read it once, mean to put it in your calendar, and remember the snacks on the evening itself.',
				how: 'You forward the email to the helper. It reads the email, its pictures and its files, and proposes what belongs in your calendar: the appointments with time and place, the deadlines, and a reminder one or two days before for anything you have to buy, pack or sign. You see every proposal first, can change the day or the time, and leave out what you do not want. For the ones you keep, a calendar invite lands in your own email, and one tap adds it to your calendar.',
				stack: [
					{ group: 'when', text: 'When an email is sent to this helper' },
					{ group: 'look', text: 'Read the pictures and files too' },
					{ group: 'think', text: 'Find the dates and what to prepare' },
					{ group: 'ask', text: 'Check first' },
					{ group: 'do', text: 'Put it in my calendar' }
				],
				result: {
					title: 'Put these 5 in your calendar?',
					lines: [
						'Buy snacks for the parents’ evening · Wed, 9 Dec',
						'Parents’ evening class 3b · Thu, 10 Dec · 19:00–20:30',
						'Hand in the signed form · Mon, 14 Dec',
						'and 2 more'
					]
				},
				questions: [],
				notes: [
					'The invites go to the email address you sign in with, and to nobody else. The school is not written to.',
					'Laamo does not see your calendar, so it cannot tell whether you are free at that time.',
					'It only proposes reminders for things the email asks for. It does not invent tasks.'
				]
			},
			de: {
				name: 'Kalender-Helfer',
				title:
					'Elternbrief weiterleiten. Termine bekommen, und die Erinnerung, die Snacks zu kaufen.',
				metaTitle: 'Aus einer E-Mail Kalendereinträge und Erinnerungen machen · Laamo',
				description:
					'Ein Helfer, der eine weitergeleitete E-Mail liest, die Kalendereinträge darin vorschlägt und Erinnerungen an das, was du vorher kaufen oder vorbereiten musst, und dir die Einladungen schickt, die du auswählst.',
				problem:
					'Im Elternbrief stehen drei Termine, ein Formular zum Abgeben und ein Satz, dass jede Familie etwas zum Knabbern mitbringen soll. Du liest ihn einmal, willst alles eintragen, und an die Snacks denkst du am Abend selbst.',
				how: 'Du leitest die E-Mail an den Helfer weiter. Er liest die E-Mail, ihre Bilder und ihre Dateien und schlägt vor, was in deinen Kalender gehört: die Termine mit Uhrzeit und Ort, die Fristen, und ein, zwei Tage vorher eine Erinnerung an alles, was du kaufen, einpacken oder unterschreiben musst. Du siehst jeden Vorschlag zuerst, kannst Tag oder Uhrzeit ändern und weglassen, was du nicht willst. Für die übrigen landet eine Kalender-Einladung in deinem eigenen Postfach, und ein Tipp trägt sie in deinen Kalender ein.',
				stack: [
					{ group: 'when', text: 'Wenn eine E-Mail an diesen Helfer geht' },
					{ group: 'look', text: 'Auch Bilder und Dateien lesen' },
					{ group: 'think', text: 'Termine finden und was vorzubereiten ist' },
					{ group: 'ask', text: 'Erst mit mir abklären' },
					{ group: 'do', text: 'In meinen Kalender eintragen' }
				],
				result: {
					title: 'Diese 5 in deinen Kalender eintragen?',
					lines: [
						'Knabberzeug für den Elternabend kaufen · Mi., 9. Dez.',
						'Elternabend Klasse 3b · Do., 10. Dez. · 19:00–20:30',
						'Einverständniserklärung abgeben · Mo., 14. Dez.',
						'und 2 weitere'
					]
				},
				questions: [],
				notes: [
					'Die Einladungen gehen an die E-Mail-Adresse, mit der du dich anmeldest, und an niemanden sonst. Die Schule bekommt keine Post.',
					'Laamo sieht deinen Kalender nicht und kann daher nicht sagen, ob du zu der Zeit frei bist.',
					'Er schlägt nur Erinnerungen an Dinge vor, um die die E-Mail bittet. Er erfindet keine Aufgaben.'
				]
			}
		}
	},
	...TASK_USE_CASES
];

export function useCase(slug: string): UseCase | undefined {
	return USE_CASES.find((u) => u.slug === slug);
}

/** Labels for the use-case pages, per language. */
export const UI: Record<
	Lang,
	{
		listTitle: string;
		listMeta: string;
		listLead: string;
		/** What a helper is, in a few paragraphs (the list page). */
		whatTitle: string;
		what: string[];
		problem: string;
		how: string;
		result: string;
		setup: string;
		faq: string;
		others: string;
		join: string;
		joinBody: string;
		tryIt: string;
		all: string;
	}
> = {
	en: {
		listTitle: 'What a helper can do for you',
		listMeta:
			'Helpers for small businesses: find customers, watch competitors, sum up news and emails · Laamo',
		listLead:
			'Each helper is a short stack of bricks you can change. Start with one of these, or describe your own.',
		whatTitle: 'What is a helper?',
		what: [
			'A helper is a small AI agent for one recurring task. It is a short stack of bricks: when it runs, where it looks, what it thinks about, what it does with the result, and when it asks you first.',
			'You don’t write prompts or connect tools. You pick a helper, answer up to three questions in your own words, and it runs on its schedule. The result lands in your Feed, in your chat or in a list you can download.',
			'Every brick can be changed, and you can stack your own from nothing. Anything a helper wants to send to someone else waits for your OK.'
		],
		problem: 'The problem',
		how: 'How the helper does it',
		result: 'What lands in your Feed',
		setup: 'You set it up with',
		faq: 'Questions',
		others: 'More helpers',
		join: 'Get your invite',
		joinBody: "Join the waiting list and we'll write when it's your turn.",
		tryIt: 'Try it now, no account',
		all: 'All helpers'
	},
	de: {
		listTitle: 'Was ein Helfer für dich tun kann',
		listMeta:
			'Helfer für kleine Unternehmen: Kunden finden, Mitbewerber beobachten, Nachrichten und E-Mails zusammenfassen · Laamo',
		listLead:
			'Jeder Helfer ist ein kurzer Stapel Bausteine, den du ändern kannst. Fang mit einem davon an oder beschreib deinen eigenen.',
		whatTitle: 'Was ist ein Helfer?',
		what: [
			'Ein Helfer ist ein kleiner KI-Agent für eine wiederkehrende Aufgabe. Er ist ein kurzer Stapel Bausteine: wann er läuft, wo er nachsieht, worüber er nachdenkt, was er mit dem Ergebnis tut und wann er dich erst fragt.',
			'Du schreibst keine Prompts und verbindest keine Werkzeuge. Du suchst dir einen Helfer aus, beantwortest bis zu drei Fragen in deinen eigenen Worten, und er läuft nach seinem Zeitplan. Das Ergebnis landet in deinem Feed, in deinem Chat oder in einer Liste zum Herunterladen.',
			'Jeder Baustein lässt sich ändern, und du kannst deinen eigenen Stapel von null aufbauen. Alles, was ein Helfer an jemand anderen schicken will, wartet auf dein OK.'
		],
		problem: 'Das Problem',
		how: 'So macht es der Helfer',
		result: 'Was in deinem Feed landet',
		setup: 'Du richtest ihn ein mit',
		faq: 'Fragen',
		others: 'Weitere Helfer',
		join: 'Hol dir deine Einladung',
		joinBody: 'Trag dich in die Warteliste ein, und wir schreiben dir, wenn du dran bist.',
		tryIt: 'Jetzt ausprobieren, ohne Konto',
		all: 'Alle Helfer'
	}
};
