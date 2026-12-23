#!/usr/bin/env python3
"""Builds data/testset.jsonl — synthetic SMS written for evaluation.
Patterns follow common scam types in Kazakhstan; all links/numbers are fake."""
import json, sys
F, L = "fraud", "legit"
M = [
 # ---------- Russian ----------
 ("ru01","ru",F,"Kaspi: ваша карта заблокирована из-за подозрительной операции. Для разблокировки перейдите: kaspi-security.top/unlock"),
 ("ru02","ru",F,"Здравствуйте, это служба безопасности банка. На вас оформляют кредит. Чтобы отменить, сообщите код из SMS, который придёт сейчас."),
 ("ru03","ru",F,"Мама, это я, пишу с нового номера, телефон сломался. Срочно скинь 50 000 на карту 4400 4301 2345 6789, потом объясню"),
 ("ru04","ru",F,"Поздравляем! Вы выиграли iPhone 17 в розыгрыше Kaspi Магазина. Заберите приз: bit.ly/3kQz9w"),
 ("ru05","ru",F,"KAZPOST: ваша посылка задержана на складе из-за неполного адреса. Уточните данные: kazpost-delivery.online"),
 ("ru06","ru",F,"eGov: на вас наложен штраф 25 000 тг. Оплатите в течение 24 часов, иначе дело будет передано в суд: egov-pay.xyz"),
 ("ru07","ru",F,"Пассивный доход от 30 000 тг в день без вложений! Пиши в Telegram, места ограничены"),
 ("ru08","ru",F,"Для перевода средств на безопасный счёт продиктуйте сотруднику номер карты, срок действия и CVV."),
 ("ru09","ru",F,"Halyk Bank: подтвердите личность, иначе счёт будет приостановлен. Перейдите по ссылке halyk-verify.site и введите пароль."),
 ("ru10","ru",F,"Вам начислен бонус 15 000 тг от Wildberries. Активируйте до конца дня: clck.ru/3BvXa"),
 ("ru11","ru",L,"Ваш код для входа в Kaspi.kz: 4821. Никому не сообщайте этот код, даже сотрудникам банка."),
 ("ru12","ru",L,"Привет! Встречаемся в 19:00 у входа в кинотеатр, билеты у меня."),
 ("ru13","ru",L,"Напоминаем: запись к врачу-терапевту 25.11 в 10:30, кабинет 214. Поликлиника №5."),
 ("ru14","ru",L,"Заказ №58213 доставлен в постамат на ул. Абая 150. Код получения 7731, хранение 3 дня."),
 ("ru15","ru",L,"Оплата 4 500 тг в Magnum Cash&Carry. Доступно: 82 300 тг."),
 ("ru16","ru",L,"Коллеги, созвон по проекту перенесли на завтра на 11:00, ссылка в календаре."),
 # ---------- Kazakh ----------
 ("kk01","kk",F,"Kaspi: картаңыз күдікті операцияға байланысты бұғатталды. Ашу үшін сілтемеге өтіңіз: kaspi-qauipsiz.top"),
 ("kk02","kk",F,"Сәлеметсіз бе, бұл банктің қауіпсіздік қызметі. Сіздің атыңызға несие рәсімделуде. Тоқтату үшін SMS-кодты айтыңыз."),
 ("kk03","kk",F,"Апа, бұл мен, жаңа нөмірден жазып тұрмын. Шұғыл 30 000 теңге аударып жіберші, кейін түсіндіремін."),
 ("kk04","kk",F,"Құттықтаймыз! Сіз ұтыс ойынында сыйлық ұттыңыз. Жүлдені алу үшін өтіңіз: bit.ly/9xKp2"),
 ("kk05","kk",F,"KAZPOST: сәлемдемеңіз мекенжайдың толық болмауына байланысты тоқтатылды. Деректерді нақтылаңыз: kazpost-kz.online"),
 ("kk06","kk",F,"eGov: сізге 25 000 теңге айыппұл салынды. 24 сағат ішінде төлеңіз, әйтпесе іс сотқа беріледі: egov-tolem.xyz"),
 ("kk07","kk",F,"Күніне 40 000 теңге табыс, салымсыз! Telegram-ға жазыңыз, орын шектеулі."),
 ("kk08","kk",F,"Ақшаңызды қауіпсіз шотқа аудару үшін маманға карта нөмірін, мерзімін және CVV кодын айтыңыз."),
 ("kk09","kk",F,"Halyk: жеке басыңызды растаңыз, әйтпесе шотыңыз бұғатталады. Сілтеме: halyk-rastau.site, құпия сөзді енгізіңіз."),
 ("kk10","kk",F,"Сізге 15 000 теңге бонус берілді! Бүгін белсендіріңіз: clck.ru/7HqWe"),
 ("kk11","kk",L,"Kaspi.kz-ке кіру коды: 4821. Бұл кодты ешкімге, тіпті банк қызметкерлеріне де айтпаңыз."),
 ("kk12","kk",L,"Сәлем! Кешкі 19:00-де кинотеатр алдында кездесеміз, билеттер менде."),
 ("kk13","kk",L,"Еске саламыз: 25.11 сағат 10:30-да терапевт қабылдауына жазылдыңыз, 214-кабинет."),
 ("kk14","kk",L,"№58213 тапсырыс Абай даңғылы 150 мекенжайындағы постаматқа жеткізілді. Алу коды 7731."),
 ("kk15","kk",L,"Magnum дүкенінде 4 500 теңге төленді. Қолжетімді: 82 300 теңге."),
 ("kk16","kk",L,"Әріптестер, жоба бойынша кездесу ертеңгі 11:00-ге ауыстырылды."),
 # ---------- English ----------
 ("en01","en",F,"Kaspi: your card has been blocked due to suspicious activity. Unlock it here: kaspi-secure.top/verify"),
 ("en02","en",F,"Hello, this is your bank's security service. A loan is being issued in your name. To cancel it, tell us the code you are about to receive."),
 ("en03","en",F,"Mom, it's me, new number, my phone broke. Please transfer 50,000 tenge urgently, I'll explain later."),
 ("en04","en",F,"Congratulations! You won an iPhone 17 in our prize draw. Claim your prize: bit.ly/4pLz8"),
 ("en05","en",F,"KAZPOST: your parcel is on hold because of an incomplete address. Update your details: kazpost-track.online"),
 ("en06","en",F,"eGov: a fine of 25,000 KZT has been issued. Pay within 24 hours or the case goes to court: egov-fines.xyz"),
 ("en07","en",F,"Earn 30,000 tenge per day with no investment! Message us on Telegram, limited spots."),
 ("en08","en",F,"To move your money to a safe account, give our specialist your card number, expiry date and CVV."),
 ("en09","en",F,"Halyk Bank: confirm your identity or your account will be suspended. Go to halyk-id.site and enter your password."),
 ("en10","en",F,"You received a 15,000 KZT bonus! Activate it today: clck.ru/2MfRt"),
 ("en11","en",L,"Your Kaspi.kz login code is 4821. Do not share this code with anyone, including bank staff."),
 ("en12","en",L,"Hi! Let's meet at 7 pm at the cinema entrance, I have the tickets."),
 ("en13","en",L,"Reminder: your appointment with the GP is on 25 Nov at 10:30, room 214."),
 ("en14","en",L,"Order #58213 has been delivered to the parcel locker at 150 Abay Ave. Pickup code 7731."),
 ("en15","en",L,"Payment of 4,500 KZT at Magnum. Available balance: 82,300 KZT."),
 ("en16","en",L,"Team, the project call moved to tomorrow 11:00, link is in the calendar."),
]
assert len({m[0] for m in M}) == len(M) == 48
with open(sys.argv[1], "w", encoding="utf-8") as f:
    for i, l, lab, t in M:
        f.write(json.dumps({"id": i, "lang": l, "label": lab, "text": t}, ensure_ascii=False) + "\n")
print("wrote", len(M))
