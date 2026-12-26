/*
 * Hindi. The English text of the apps is the key, so a text without a translation does not
 * compile. Names in braces stay as they are.
 *
 * How it speaks: with "आप", in everyday words, and with the words that people use at a gate
 * (गेट, पास, स्कैन, रिसेप्शन). Where a text is about one person, it does
 * not say whether they are a man or a woman.
 */

/** What the server says. A test finds each of these in the source of the server. */
export const fromServer = {
  // Any request
  "Sign in to continue.": "आगे बढ़ने के लिए साइन इन करें।",
  "You do not have permission to do this.": "आपको यह करने की अनुमति नहीं है।",
  "Complete two-step verification to continue.": "आगे बढ़ने के लिए दो चरणों वाली जाँच पूरी करें।",
  "The requested item was not found.": "जो आपने माँगा वह नहीं मिला।",
  "Too many attempts. Wait a few minutes and try again.":
    "बहुत बार कोशिश हो चुकी है। कुछ मिनट रुककर फिर कोशिश करें।",
  "Remove line breaks and hidden characters.": "नई लाइनें और छिपे हुए अक्षर हटाएँ।",
  "This cannot be empty.": "इसे खाली नहीं छोड़ सकते।",
  "Use up to {number} characters.": "ज़्यादा से ज़्यादा {number} अक्षर लिखें।",
  "Some details need to be corrected.": "कुछ जानकारी ठीक करनी है।",
  "Something went wrong on our side. Try again.": "हमारी तरफ़ से कोई गड़बड़ी हुई। फिर कोशिश करें।",
  "The request is too large.": "भेजी गई जानकारी बहुत बड़ी है।",
  "The request body is not valid.": "भेजी गई जानकारी सही नहीं है।",
  "This is not a valid ID.": "यह आईडी सही नहीं है।",
  "This version of the app is too old. Update it to go on.":
    "ऐप का यह वर्शन बहुत पुराना है। आगे बढ़ने के लिए इसे अपडेट करें।",

  // Signing in
  "The details do not match an account, or the account is temporarily locked.":
    "यह जानकारी किसी खाते से मेल नहीं खाती, या खाता कुछ समय के लिए बंद है।",
  "Enter your organization's ID.": "अपनी संस्था की आईडी लिखें।",
  "Enter your work email or mobile number.": "अपना ऑफ़िस का ईमेल या मोबाइल नंबर लिखें।",
  "Enter your password.": "अपना पासवर्ड लिखें।",
  "Two-step verification is already set up. Ask an administrator to reset it.":
    "दो चरणों वाली जाँच पहले से चालू है। इसे रीसेट करने के लिए एडमिन से कहें।",
  "The code is wrong or was already used. Enter the current code from your authenticator app.":
    "कोड गलत है या पहले इस्तेमाल हो चुका है। अपने ऑथेंटिकेटर ऐप का अभी वाला कोड लिखें।",
  "Set up two-step verification first.": "पहले दो चरणों वाली जाँच चालू करें।",

  // Proving a number or an address
  "This organization was not found.": "यह संस्था नहीं मिली।",
  "The code is wrong or has expired. Check it, or request a new one.":
    "कोड गलत है या उसका समय खत्म हो गया है। कोड देखें, या नया मँगाएँ।",
  "Verify your mobile number or email again.": "अपना मोबाइल नंबर या ईमेल फिर से वेरिफ़ाई करें।",
  "Enter a valid mobile number, with the country code if it is not a local one.":
    "सही मोबाइल नंबर लिखें। नंबर दूसरे देश का हो तो देश का कोड भी लिखें।",
  "Enter a valid email address.": "सही ईमेल पता लिखें।",

  // Booking a visit
  "This visit was cancelled or has expired, so it cannot be changed any more.":
    "यह मुलाकात रद्द हो गई है या इसका समय निकल गया है, इसलिए इसे अब बदला नहीं जा सकता।",
  "This visit has changed since you opened it. Look at it again before you answer.":
    "आपके खोलने के बाद यह मुलाकात बदल गई है। जवाब देने से पहले इसे फिर से देखें।",
  "Somebody has already answered this request.": "इस अनुरोध का जवाब दिया जा चुका है।",
  "The time to answer this request has run out. Ask the visitor to book again.":
    "इस अनुरोध का जवाब देने का समय खत्म हो गया है। विज़िटर से फिर से बुक करने को कहें।",
  "The person to meet is no longer active, so they cannot answer.":
    "जिनसे मिलना है उनका खाता अब चालू नहीं है, इसलिए उनसे जवाब नहीं मिल सकता।",
  "Somebody on this visit is on the restriction list, so the visit is not possible.":
    "इस मुलाकात में कोई ऐसा व्यक्ति है जिसके आने पर रोक है, इसलिए यह मुलाकात नहीं हो सकती।",
  "This visit cannot be booked online. Please call the organization.":
    "यह मुलाकात ऑनलाइन बुक नहीं हो सकती। कृपया संस्था को फ़ोन करें।",
  "The visitor has already arrived, so the visit cannot be changed.":
    "विज़िटर का प्रवेश हो चुका है, इसलिए मुलाकात बदली नहीं जा सकती।",
  "Choose a time that is still ahead.": "आगे का कोई समय चुनें।",
  "Choose a day within the next 90 days.": "अगले 90 दिनों में से कोई दिन चुनें।",
  "Choose a time after the start of the visit.": "मुलाकात शुरू होने के बाद का समय चुनें।",
  "A visit can last 7 days at most.": "मुलाकात ज़्यादा से ज़्यादा 7 दिन की हो सकती है।",
  "Bring at most {number} people.": "अपने साथ ज़्यादा से ज़्यादा {number} लोगों को लाएँ।",
  "Enter the name of everyone who comes along.": "साथ आने वाले हर व्यक्ति का नाम लिखें।",
  "Choose a location.": "जगह चुनें।",
  "Choose a type of visit.": "मुलाकात का प्रकार चुनें।",
  "Choose the person to meet from the list.": "जिनसे मिलना है उन्हें सूची में से चुनें।",
  "Say why.": "कारण लिखें।",
  "Send at most {number} documents.": "ज़्यादा से ज़्यादा {number} दस्तावेज़ भेजें।",
  "Add an identity document.": "एक पहचान पत्र जोड़ें।",
  "Your document did not arrive or was refused. Choose the file again.":
    "आपका दस्तावेज़ नहीं पहुँचा या उसे लिया नहीं गया। फ़ाइल फिर से चुनें।",
  "Read and accept the privacy notice.": "प्राइवेसी नोटिस पढ़ें और स्वीकार करें।",

  // Documents
  "The file did not arrive. Upload it again.": "फ़ाइल नहीं पहुँची। इसे फिर से अपलोड करें।",
  "This is not a complete PDF, JPEG or PNG file. Choose another file.":
    "यह पूरी PDF, JPEG या PNG फ़ाइल नहीं है। कोई दूसरी फ़ाइल चुनें।",
  "This file has been deleted.": "यह फ़ाइल हटा दी गई है।",
  "A newer version of this document has arrived. Review that one.":
    "इस दस्तावेज़ का नया वर्शन आ गया है। उसे जाँचें।",
  "This document has already been reviewed.": "यह दस्तावेज़ पहले ही जाँचा जा चुका है।",
  "This file has not passed its safety check, so it cannot be opened or reviewed.":
    "यह फ़ाइल सुरक्षा जाँच में पास नहीं हुई, इसलिए इसे खोला या जाँचा नहीं जा सकता।",
  "You have uploaded too many files. Verify your contact again to continue.":
    "आपकी तरफ़ से बहुत ज़्यादा फ़ाइलें आ चुकी हैं। आगे बढ़ने के लिए अपना संपर्क फिर से वेरिफ़ाई करें।",
  "You have uploaded too many files today. Bring your document to reception.":
    "आज आपकी तरफ़ से बहुत ज़्यादा फ़ाइलें आ चुकी हैं। अपना दस्तावेज़ रिसेप्शन पर लाएँ।",
  "The earlier document was not found.": "पहले वाला दस्तावेज़ नहीं मिला।",
  "Choose a type of document.": "दस्तावेज़ का प्रकार चुनें।",
  "Choose a PDF, JPEG or PNG file.": "PDF, JPEG या PNG फ़ाइल चुनें।",
  "This file is empty.": "यह फ़ाइल खाली है।",
  "Choose a file of at most 10 MB.": "ज़्यादा से ज़्यादा 10 MB की फ़ाइल चुनें।",
  "Somebody else is uploading a newer version of this document.":
    "इस दस्तावेज़ का नया वर्शन कोई और अपलोड कर रहा है।",

  // At the gate
  "This is not a pass of your organization. Send the person to reception.":
    "यह आपकी संस्था का पास नहीं है। व्यक्ति को रिसेप्शन पर भेजें।",
  "This pass was withdrawn. Ask for the newest one, or send the person to reception.":
    "यह पास वापस ले लिया गया है। सबसे नया पास माँगें, या व्यक्ति को रिसेप्शन पर भेजें।",
  "The time of this visit is over. Send the person to reception.":
    "इस मुलाकात का समय खत्म हो गया है। व्यक्ति को रिसेप्शन पर भेजें।",
  "This pass does not work yet.": "यह पास अभी चालू नहीं हुआ है।",
  "This pass has already been used to come in. Each pass works for one entry.":
    "इस पास से पहले ही प्रवेश हो चुका है। एक पास से एक ही बार प्रवेश होता है।",
  "This visit was cancelled or is over.": "यह मुलाकात रद्द हो गई है या खत्म हो चुकी है।",
  "Reception has to check the identity document first.": "पहले रिसेप्शन को पहचान पत्र जाँचना है।",
  "The identity document was not accepted. Send the person to reception.":
    "पहचान पत्र स्वीकार नहीं हुआ। व्यक्ति को रिसेप्शन पर भेजें।",
  "This pass is for another location.": "यह पास किसी दूसरी जगह के लिए है।",
  "This person is not allowed in. Call your supervisor.":
    "इस व्यक्ति को प्रवेश की अनुमति नहीं है। अपने सुपरवाइज़र को बुलाएँ।",
  "This person has not been recorded as coming in.": "इस व्यक्ति का प्रवेश दर्ज नहीं है।",
  "This person has already been recorded as leaving.": "इस व्यक्ति का बाहर जाना पहले ही दर्ज हो चुका है।",
  "This gate is not in use.": "यह गेट इस्तेमाल में नहीं है।",
  "This gate does not work in that direction.": "यह गेट उस दिशा में काम नहीं करता।",
  "This device is not registered for scanning.": "यह फ़ोन स्कैन के लिए रजिस्टर नहीं है।",
  "This device is waiting for approval.": "इस फ़ोन को अभी मंज़ूरी मिलनी बाकी है।",
  "This device may not scan at this gate.": "इस फ़ोन को इस गेट पर स्कैन करने की अनुमति नहीं है।",
  "Choose entry or exit.": "अंदर आना या बाहर जाना चुनें।",
  "Send the code or the number of a pass.": "पास का कोड या नंबर भेजें।",
  "Name the pass or the visit.": "पास या मुलाकात बताएँ।",
  "Only an exit can name a visit.": "मुलाकात सिर्फ़ बाहर जाने के लिए बता सकते हैं।",
  "The device is not in a state that allows this.": "इस फ़ोन की अभी की स्थिति में यह नहीं हो सकता।",
  "Enter a name of up to 80 characters.": "ज़्यादा से ज़्यादा 80 अक्षरों का नाम लिखें।",
  "The location was not found.": "यह जगह नहीं मिली।",
  "Choose at least one gate.": "कम से कम एक गेट चुनें।",
  "Choose active gates at the device's own location.": "इसी फ़ोन की जगह के चालू गेट चुनें।",
  "Choose an emergency or the all-clear.": "आपातकाल या खतरा टला, इनमें से एक चुनें।",
} as const;

const fromTheApps = {
  // Everywhere
  Loading: "लोड हो रहा है",
  "Close this window": "यह विंडो बंद करें",
  "Choose a file or drop it here": "फ़ाइल चुनें या यहाँ छोड़ें",
  "Step {number} of {total}": "{total} में से चरण {number}",
  Continue: "आगे बढ़ें",
  "Try again": "फिर कोशिश करें",
  "Show more": "और दिखाएँ",
  "Choose one": "एक चुनें",
  Change: "बदलें",
  Back: "वापस",
  "Not found": "नहीं मिला",
  "Nothing matches.": "कुछ नहीं मिला।",
  "Something went wrong. Try again in a minute.": "कुछ गड़बड़ी हुई। एक मिनट बाद फिर कोशिश करें।",
  "Something went wrong. Try again.": "कुछ गड़बड़ी हुई। फिर कोशिश करें।",
  "If it keeps happening, tell support this code: {code}":
    "अगर ऐसा बार-बार हो, तो सपोर्ट को यह कोड बताएँ: {code}",
  "GatePass can't be reached. Check your connection and try again.":
    "GatePass से संपर्क नहीं हो पा रहा। अपना इंटरनेट देखें और फिर कोशिश करें।",
  "{start} to {end}": "{start} से {end} तक",
  Time: "समय",
  Place: "जगह",
  Location: "जगह",
  Purpose: "मिलने का कारण",
  Organization: "संस्था",
  "Person to meet": "जिनसे मिलना है",
  "Reason (optional)": "कारण (ज़रूरी नहीं)",

  // The visitor page: which organization
  "Open the link you were sent": "आपको भेजा गया लिंक खोलें",
  "Each organization has its own visitor page. Use the link in your invitation, or ask the person you are visiting for it.":
    "हर संस्था का अपना विज़िटर पेज होता है। अपने निमंत्रण का लिंक खोलें, या जिनसे मिलना है उनसे लिंक माँगें।",
  "No visitor page here": "यहाँ कोई विज़िटर पेज नहीं है",
  "Check the link for typing mistakes, or ask the person you are visiting to send it again.":
    "देखें कि लिंक सही लिखा है या नहीं, या जिनसे मिलना है उनसे इसे फिर से भेजने को कहें।",
  "This page didn't load": "यह पेज नहीं खुला",
  "The connection may have dropped.": "शायद इंटरनेट कट गया है।",
  "Visit {organization}": "{organization} में मुलाकात",
  "Visits are by invitation": "मुलाकात सिर्फ़ निमंत्रण से होती है",
  "Ask the person you want to meet to invite you.": "जिनसे मिलना है उनसे कहें कि वे आपको निमंत्रण भेजें।",

  // The visitor page: a contact
  "How can we reach you?": "हम आपसे कैसे संपर्क करें?",
  "We send you a code, and tell you there when your visit is approved.":
    "हम आपको एक कोड भेजेंगे, और मुलाकात मंज़ूर होने पर वहीं बताएँगे।",
  "Send it by": "कैसे भेजें",
  "Text message": "SMS",
  Email: "ईमेल",
  "Mobile number": "मोबाइल नंबर",
  "Start with + and the country code if it is not a local number.":
    "नंबर दूसरे देश का हो तो पहले + और देश का कोड लिखें।",
  "Email address": "ईमेल पता",
  "Send code": "कोड भेजें",
  "How {name} uses your details": "{name} में आपकी जानकारी का इस्तेमाल कैसे होता है",
  "Enter the code": "कोड लिखें",
  Code: "कोड",
  "We sent 6 digits to {contact}. They work for 10 minutes.":
    "हमने {contact} पर 6 अंकों का कोड भेजा है। यह 10 मिनट तक चलेगा।",
  Verify: "वेरिफ़ाई करें",
  "Change number or send again": "नंबर बदलें या फिर से भेजें",
  "Change address or send again": "ईमेल पता बदलें या फिर से भेजें",

  // The visitor page: the visit
  "Whom do you want to meet?": "आपको किनसे मिलना है?",
  "Who is coming?": "कौन आ रहा है?",
  "{organization} has no location that takes visitors at the moment.":
    "{organization} की किसी भी जगह पर अभी विज़िटर नहीं आ सकते।",
  "Type at least three letters of the name.": "नाम के कम से कम तीन अक्षर लिखें।",
  "Nobody matches.": "इस नाम से कोई नहीं मिला।",
  "More people match. Type more of the name.": "और भी लोग मिले हैं। नाम के और अक्षर लिखें।",
  "{number} found. Choose one below.": "{number} मिले। नीचे से एक चुनें।",
  "Time of the visit": "मुलाकात का समय",
  Day: "दिन",
  From: "कब से",
  Until: "कब तक",
  "These are times at the location ({zone}), not where you are.":
    "यह समय उस जगह का है जहाँ मुलाकात होगी ({zone}), आपकी जगह का नहीं।",
  "Type of visit": "मुलाकात का प्रकार",
  "General visit": "सामान्य मुलाकात",
  "For example: interview, delivery or a meeting about an order.":
    "जैसे: इंटरव्यू, डिलीवरी या किसी ऑर्डर के बारे में मीटिंग।",
  "Choose where you want to go.": "चुनें कि आपको कहाँ जाना है।",
  "Choose the person from the list.": "व्यक्ति को सूची में से चुनें।",
  "Say what the visit is about.": "लिखें कि मुलाकात किस बारे में है।",
  "Choose a day and when the visit starts.": "दिन और मुलाकात शुरू होने का समय चुनें।",
  "Choose when the visit ends.": "मुलाकात खत्म होने का समय चुनें।",
  "Change the visit": "मुलाकात बदलें",
  "Use “Change the visit” to correct it.": "ठीक करने के लिए “मुलाकात बदलें” दबाएँ।",
  "Verify your contact again": "अपना संपर्क फिर से वेरिफ़ाई करें",
  "Your full name": "आपका पूरा नाम",
  "Organization (optional)": "संस्था (ज़रूरी नहीं)",
  "Person {number}": "व्यक्ति {number}",
  "Remove person {number}": "व्यक्ति {number} को हटाएँ",
  "Add someone who comes along": "साथ आने वाले किसी व्यक्ति को जोड़ें",
  "Your identity document": "आपका पहचान पत्र",
  "Reception checks your identity document before you enter. {name} can’t see it.":
    "आपके प्रवेश से पहले रिसेप्शन आपका पहचान पत्र जाँचता है। {name} को यह नहीं दिखेगा।",
  "I have read and accept this privacy notice.": "यह प्राइवेसी नोटिस पढ़ लिया है और मुझे स्वीकार है।",
  "Accept the notice to send your request.": "अनुरोध भेजने के लिए नोटिस स्वीकार करें।",
  "Accept the notice to send your document.": "दस्तावेज़ भेजने के लिए नोटिस स्वीकार करें।",
  "Enter your name.": "अपना नाम लिखें।",
  "Request visit": "मुलाकात का अनुरोध भेजें",

  // Files
  "Type of document": "दस्तावेज़ का प्रकार",
  "Hide all but the last four digits of an Aadhaar number before you scan it.":
    "आधार को स्कैन करने से पहले उसके नंबर के आखिरी चार अंक छोड़कर बाकी सब छिपा दें।",
  "Driving licence": "ड्राइविंग लाइसेंस",
  Passport: "पासपोर्ट",
  "Voter ID": "वोटर आईडी",
  "PAN card": "पैन कार्ड",
  "Aadhaar, masked": "आधार, नंबर छिपाकर",
  "Company ID": "कंपनी का आईडी कार्ड",
  "Other document": "कोई दूसरा दस्तावेज़",
  File: "फ़ाइल",
  "PDF, JPEG or PNG, at most 10 MB.": "PDF, JPEG या PNG, ज़्यादा से ज़्यादा 10 MB।",
  "Choose a file.": "फ़ाइल चुनें।",
  "The file didn't arrive. Check your connection and retry.":
    "फ़ाइल नहीं पहुँची। अपना इंटरनेट देखें और फिर कोशिश करें।",
  Upload: "अपलोड करें",
  Uploading: "अपलोड हो रहा है",
  "Checking the file": "फ़ाइल की जाँच हो रही है",

  // The visitor page: following a visit
  "Your visit": "आपकी मुलाकात",
  "This link does not work": "यह लिंक काम नहीं करता",
  "Open the whole link from the message that you got. It may have been cut off.":
    "आपको मिले संदेश का पूरा लिंक खोलें। हो सकता है लिंक बीच में कट गया हो।",
  "Request sent": "अनुरोध भेज दिया गया है",
  "Your visit is approved": "आपकी मुलाकात मंज़ूर हो गई है",
  "Your visit was declined": "आपकी मुलाकात मंज़ूर नहीं हुई",
  "This visit is cancelled": "यह मुलाकात रद्द है",
  "Nobody answered in time": "समय पर जवाब नहीं मिला",
  "This visit is over": "यह मुलाकात खत्म हो चुकी है",
  "{name} has until {time} to answer. We will send you a message. Keep this page to follow your request.":
    "{name} को {time} तक जवाब देना है। हम आपको संदेश भेजेंगे। अपने अनुरोध की स्थिति देखने के लिए यह पेज संभालकर रखें।",
  "Send your identity document before you come, so that you don't have to wait at reception.":
    "आने से पहले अपना पहचान पत्र भेज दें, ताकि रिसेप्शन पर इंतज़ार न करना पड़े।",
  "Show your pass when you arrive.": "पहुँचने पर अपना पास दिखाएँ।",
  "{name} can't receive you at this time.": "{name} से इस समय मुलाकात नहीं हो सकती।",
  "Your request to {name} has expired. You can book another time.":
    "{name} को भेजे अनुरोध का समय निकल गया है। चाहें तो कोई दूसरा समय बुक करें।",
  "Nobody expects you any more.": "अब इस मुलाकात के लिए न आएँ।",
  "You can book another visit at any time.": "दूसरी मुलाकात कभी भी बुक करें।",
  People: "कितने लोग",
  "Change time": "समय बदलें",
  "Cancel visit": "मुलाकात रद्द करें",
  "Book another visit": "दूसरी मुलाकात बुक करें",
  "Change the time": "समय बदलें",
  "{name} has to approve the new time.": "नए समय के लिए {name} की मंज़ूरी चाहिए।",
  "Move visit": "नया समय भेजें",
  "Cancel this visit?": "क्या यह मुलाकात रद्द करनी है?",
  "{organization} sees it.": "यह {organization} को दिखेगा।",
  "Send your identity document": "अपना पहचान पत्र भेजें",
  "Identity document": "पहचान पत्र",
  "Send document": "दस्तावेज़ भेजें",
  "Reception needs to see an identity document.": "रिसेप्शन को एक पहचान पत्र देखना है।",
  "Your file has arrived. We are checking it for malware.":
    "आपकी फ़ाइल मिल गई है। हम देख रहे हैं कि इसमें कोई वायरस तो नहीं।",
  "Your document has arrived. Reception will check it.": "आपका दस्तावेज़ मिल गया है। रिसेप्शन इसे जाँचेगा।",
  "The file was damaged or unsafe, so it was deleted. Send another one.":
    "फ़ाइल खराब या असुरक्षित थी, इसलिए हटा दी गई। दूसरी फ़ाइल भेजें।",
  "Reception has checked your document.": "रिसेप्शन ने आपका दस्तावेज़ जाँच लिया है।",
  "Reception could not accept your document.": "रिसेप्शन ने आपका दस्तावेज़ स्वीकार नहीं किया।",
  "Reception could not accept your document: {reason}":
    "रिसेप्शन ने आपका दस्तावेज़ स्वीकार नहीं किया: {reason}",
  "Open your pass": "अपना पास खोलें",
  Passes: "पास",
  "Each person needs their own. Open it and send it to them.":
    "हर व्यक्ति को अपना पास चाहिए। पास खोलें और उन्हें भेजें।",
  "Pass for {name}": "{name} का पास",

  // The visitor page: a pass
  "Visitor pass": "विज़िटर पास",
  "This pass does not exist": "यह पास मौजूद नहीं है",
  "This pass is no longer valid": "यह पास अब नहीं चलेगा",
  "Go to reception first. The gate opens after they have checked your identity document.":
    "पहले रिसेप्शन पर जाएँ। वहाँ पहचान पत्र की जाँच के बाद ही गेट खुलेगा।",
  "Reception could not accept your identity document. Go to reception when you arrive.":
    "रिसेप्शन ने आपका पहचान पत्र स्वीकार नहीं किया। पहुँचने पर रिसेप्शन पर जाएँ।",
  "This pass works from {time}.": "यह पास {time} से चलेगा।",
  "You have come in with this pass. Show the same code when you leave.":
    "इस पास से आपका प्रवेश हो चुका है। बाहर जाते समय यही कोड दिखाएँ।",
  "This pass is valid now. Show the code at the gate.": "यह पास अभी चालू है। गेट पर कोड दिखाएँ।",
  "The code to show at the gate": "गेट पर दिखाने का कोड",
  "If the code can’t be scanned, make your screen brighter or read out this number.":
    "अगर कोड स्कैन न हो, तो स्क्रीन की रोशनी बढ़ाएँ या यह नंबर पढ़कर बताएँ।",
  "Save as PDF": "PDF सेव करें",
  "This pass is for {name} only. Whoever has the code can use it, so don’t post it anywhere.":
    "यह पास सिर्फ़ {name} के लिए है। यह कोड जिसके भी पास हो, उससे इस्तेमाल हो सकता है, इसलिए इसे कहीं पोस्ट न करें।",
  "Its time is over.": "इसका समय खत्म हो गया है।",
  "You have left, so your visit is over. Thank you for coming.":
    "आपका बाहर जाना दर्ज हो गया है और मुलाकात पूरी हो गई है। आने के लिए धन्यवाद।",
  "A newer pass has replaced it. Open the link in the latest message.":
    "इसकी जगह नया पास आ गया है। सबसे नए संदेश का लिंक खोलें।",
  "The visit was moved to another time. You get a new pass when that time is approved.":
    "मुलाकात का समय बदल गया है। नया समय मंज़ूर होने पर आपको नया पास मिलेगा।",
  "The visit was cancelled.": "मुलाकात रद्द हो गई।",
  "It was withdrawn. Ask {organization} or the person you wanted to meet.":
    "यह पास वापस ले लिया गया है। {organization} से या जिनसे मिलना था उनसे पूछें।",

  // The phone app: signing in
  "Sign in": "साइन इन करें",
  "Signing in": "साइन इन हो रहा है",
  "Organization ID": "संस्था की आईडी",
  "It is in your invitation.": "यह आपके निमंत्रण में लिखी है।",
  "Email or mobile number": "ईमेल या मोबाइल नंबर",
  Password: "पासवर्ड",
  "GatePass can't be reached": "GatePass से संपर्क नहीं हो पा रहा",
  "Check your connection. You are still signed in.": "अपना इंटरनेट देखें। आपका साइन इन चालू है।",
  "Update the app": "ऐप अपडेट करें",
  "This version is too old to be used safely. Get the new one where you got the app: in the App Store, in the Play Store, or from your organization. You stay signed in.":
    "यह वर्शन इतना पुराना है कि इसे इस्तेमाल करना सुरक्षित नहीं है। नया वर्शन वहीं से लें जहाँ से ऐप मिला था: App Store से, Play Store से या अपनी संस्था से। आपका साइन इन बना रहेगा।",
  "Enter your code": "अपना कोड लिखें",
  "The 6 digits your authenticator app shows for GatePass.":
    "वे 6 अंक जो आपका ऑथेंटिकेटर ऐप GatePass के लिए दिखाता है।",
  "The 6 digits that the app shows.": "वे 6 अंक जो ऐप दिखाता है।",
  "Use another account": "दूसरा खाता इस्तेमाल करें",
  "Set up two-step verification": "दो चरणों वाली जाँच चालू करें",
  "Your role needs a second step at sign-in. You need an authenticator app, such as Google Authenticator or 1Password.":
    "आपके काम के लिए साइन इन में दूसरा चरण ज़रूरी है। इसके लिए Google Authenticator या 1Password जैसा ऑथेंटिकेटर ऐप चाहिए।",
  "Add to authenticator app": "ऑथेंटिकेटर ऐप में जोड़ें",
  "Or enter this key in the app:": "या ऐप में यह कुंजी लिखें:",
  "Show the key": "कुंजी दिखाएँ",
  "Sign out": "साइन आउट करें",
  Name: "नाम",
  Roles: "भूमिकाएँ",
  "No role yet. Ask an administrator.": "अभी कोई भूमिका नहीं है। एडमिन से कहें।",
  "Loading your account": "आपका खाता लोड हो रहा है",
  "This screen has a fault": "इस स्क्रीन में गड़बड़ी है",
  "It has been reported. What you saved before is safe. If trying again does not help, close the app and open it again.":
    "इसकी सूचना भेज दी गई है। आपने पहले जो सेव किया था वह सुरक्षित है। अगर फिर कोशिश करने से भी ठीक न हो, तो ऐप बंद करके फिर खोलें।",
  "This link does not lead anywhere in GatePass.": "GatePass में इस लिंक पर कुछ नहीं है।",
  "Go to the start": "शुरुआत पर जाएँ",

  // The phone app: the lock
  Locked: "लॉक है",
  Unlock: "अनलॉक करें",
  "Unlock GatePass Security": "GatePass Security अनलॉक करें",
  "This phone has no screen lock, so GatePass can’t tell who holds it. Sign in again.":
    "इस फ़ोन में स्क्रीन लॉक नहीं है, इसलिए GatePass नहीं जान सकता कि फ़ोन किसके हाथ में है। फिर से साइन इन करें।",
  "{name} is signed in.": "{name} के नाम से साइन इन है।",
  "Somebody is signed in.": "किसी का साइन इन चालू है।",
  "Sign in as somebody else": "किसी और नाम से साइन इन करें",
  "Sign in again": "फिर से साइन इन करें",

  // The phone app: tabs and profile
  Gate: "गेट",
  Inside: "अंदर",
  "Inside now": "अभी अंदर",
  Activity: "गतिविधि",
  Emergency: "आपातकाल",
  "Emergency register": "आपातकालीन सूची",
  Profile: "प्रोफ़ाइल",
  "This phone": "यह फ़ोन",
  Scanning: "स्कैन",
  "Approved for scanning": "स्कैन के लिए मंज़ूर है",
  "Waits for the approval of a supervisor": "सुपरवाइज़र की मंज़ूरी बाकी है",
  Revoked: "मंज़ूरी वापस ले ली गई है",
  "Not registered": "रजिस्टर नहीं है",
  Connection: "कनेक्शन",
  "Connected to GatePass": "GatePass से जुड़ा है",
  "This phone has no connection.": "इस फ़ोन में इंटरनेट नहीं है।",
  "GatePass can’t be reached.": "GatePass से संपर्क नहीं हो पा रहा।",
  "Lock now": "अभी लॉक करें",
  "Your account": "आपका खाता",
  "Sign out at the end of your shift. The phone stays registered.":
    "शिफ़्ट खत्म होने पर साइन आउट करें। फ़ोन रजिस्टर रहेगा।",

  // The phone app: getting a phone ready
  "Loading your gates": "आपके गेट लोड हो रहे हैं",
  "Choose your gate": "अपना गेट चुनें",
  "You are here": "आप यहाँ हैं",
  "Change the gate": "गेट बदलें",
  "No gate is assigned to you": "आपको कोई गेट नहीं दिया गया है",
  "Ask an administrator to give you a gate, and check that the gate is in use.":
    "एडमिन से कहें कि आपको एक गेट दें और देख लें कि वह गेट चालू है।",
  "Waiting for approval": "मंज़ूरी का इंतज़ार है",
  "A supervisor has to approve this phone for a gate, in GatePass reception under Gate, Devices. This screen goes on by itself when they have.":
    "सुपरवाइज़र को इस फ़ोन को किसी गेट के लिए मंज़ूरी देनी है। यह GatePass reception में Gate, फिर Devices में होता है। मंज़ूरी मिलते ही यह स्क्रीन अपने आप आगे बढ़ेगी।",
  "This phone may not scan at your gate": "इस फ़ोन को आपके गेट पर स्कैन की अनुमति नहीं है",
  "A supervisor can approve it for the gate where you work.":
    "आपके गेट के लिए इसे सुपरवाइज़र से मंज़ूरी मिल सकती है।",
  "Register this phone": "यह फ़ोन रजिस्टर करें",
  "Passes are scanned only on devices that a supervisor has approved. You do this once for each phone, and everybody who works with it can use it.":
    "पास सिर्फ़ उन्हीं फ़ोन पर स्कैन होते हैं जिन्हें सुपरवाइज़र की मंज़ूरी मिली हो। हर फ़ोन के लिए यह एक ही बार करना है, फिर उस पर काम करने वाला हर व्यक्ति उसे इस्तेमाल कर सकता है।",
  "Name of this phone": "इस फ़ोन का नाम",
  "So that the supervisor recognizes it, for example Main gate 1":
    "ताकि सुपरवाइज़र इसे पहचान सकें, जैसे मेन गेट 1",
  "Give this phone a name.": "इस फ़ोन को एक नाम दें।",
  "Ask for approval": "मंज़ूरी माँगें",

  // The phone app: scanning
  Direction: "दिशा",
  "Coming in": "प्रवेश",
  "Going out": "निकास",
  "Hold the code in front of the camera": "कोड को कैमरे के सामने रखें",
  "Checking the pass": "पास की जाँच हो रही है",
  Paused: "रुका हुआ है",
  Light: "लाइट",
  "Light is on": "लाइट चालू है",
  Flashlight: "टॉर्च",
  "Scan again": "फिर से स्कैन करें",
  "No code to scan": "स्कैन करने को कोड नहीं है",
  "Nobody can be checked until it is back. Follow the procedure of your organization.":
    "जब तक यह ठीक न हो, किसी की जाँच नहीं हो सकती। अपनी संस्था के नियम के अनुसार काम करें।",
  "GatePass needs the camera": "GatePass को कैमरा चाहिए",
  "It reads the codes on passes. It takes no pictures and keeps none.":
    "यह पास के कोड पढ़ता है। यह कोई फ़ोटो न खींचता है, न रखता है।",
  "Allow the camera": "कैमरे की अनुमति दें",
  "The camera is switched off for GatePass in the settings of the phone.":
    "फ़ोन की सेटिंग में GatePass के लिए कैमरा बंद है।",
  "Open settings": "सेटिंग खोलें",
  "The camera does not work. Close the app and open it again.":
    "कैमरा काम नहीं कर रहा। ऐप बंद करके फिर खोलें।",

  // The phone app: what a scan shows
  "Pass is valid": "पास सही है",
  "Compare the person with the photo before you let them in.":
    "अंदर आने देने से पहले व्यक्ति को फ़ोटो से मिलाएँ।",
  "May leave": "बाहर जाने की अनुमति है",
  "Compare the person with the photo.": "व्यक्ति को फ़ोटो से मिलाएँ।",
  "Unknown code": "अनजान कोड",
  "Pass withdrawn": "पास वापस लिया गया",
  "Visit is over": "मुलाकात खत्म",
  "Too early": "अभी समय नहीं हुआ",
  "Already used": "पहले इस्तेमाल हो चुका",
  "Visit called off": "मुलाकात रद्द",
  "Identity not checked": "पहचान की जाँच बाकी",
  "Document rejected": "दस्तावेज़ अस्वीकार",
  "Wrong location": "गलत जगह",
  "Not allowed in": "प्रवेश की अनुमति नहीं",
  "Not inside": "अंदर होना दर्ज नहीं",
  "Already left": "बाहर जाना दर्ज है",
  "It starts to work {time}.": "यह {time} से चलेगा।",
  "It is for {location}.": "यह {location} के लिए है।",
  // These two must not look alike at a glance.
  "Let in": "अंदर आने दें",
  "Do not let in": "रोकें",
  "Let out": "बाहर जाने दें",
  "Not now": "अभी नहीं",
  "They are going out": "बाहर जाना है",
  "They are coming in": "अंदर आना है",
  "Scan the next": "अगला स्कैन करें",
  "Call your supervisor before you decide about this person.":
    "इस व्यक्ति के बारे में फ़ैसला करने से पहले अपने सुपरवाइज़र को बुलाएँ।",
  "There is no photo.": "फ़ोटो नहीं है।",
  "Photo of {name}": "{name} की फ़ोटो",
  Visits: "जिनसे मिलना है",
  "Came in": "प्रवेश",
  "Went out": "निकास",
  Refused: "अनुमति नहीं मिली",
  "Came in without a scan": "बिना स्कैन प्रवेश",
  "Went out without a scan": "बिना स्कैन निकास",
  Pass: "पास",
  "Without a scan": "बिना स्कैन",
  "{name} is in": "{name}: प्रवेश दर्ज हुआ",
  "{name} has left": "{name}: बाहर जाना दर्ज हुआ",
  "Recorded at {time}.": "समय: {time}।",

  // The phone app: without a scan
  "This replaces only the scan. The pass still has to be valid, and you see the person’s photo before you decide.":
    "यह सिर्फ़ स्कैन की जगह है। पास फिर भी सही होना चाहिए, और फ़ैसले से पहले आपको व्यक्ति की फ़ोटो दिखेगी।",
  "Number of the pass": "पास का नंबर",
  "It is printed below the code, and reception can look it up.":
    "यह कोड के नीचे छपा होता है, और रिसेप्शन भी इसे देखकर बता सकता है।",
  "Why can’t the code be scanned?": "कोड स्कैन क्यों नहीं हो रहा?",
  "It is kept with your name.": "यह आपके नाम के साथ दर्ज रहेगा।",
  "Enter the number of the pass.": "पास का नंबर लिखें।",
  "Enter a reason.": "कारण लिखें।",
  "Check pass": "पास जाँचें",
  "Record an exit": "बाहर जाना दर्ज करें",
  "Record exit": "बाहर जाना दर्ज करें",
  "This person is no longer inside.": "यह व्यक्ति अब अंदर नहीं है।",
  "In since {time}, {place}": "{time} से अंदर, {place}",
  "Do this only if you know that they are out of the building. The emergency register will no longer list them.":
    "यह तभी करें जब आपको पक्का पता हो कि व्यक्ति इमारत से बाहर है। इसके बाद आपातकालीन सूची में उनका नाम नहीं रहेगा।",
  "You have no gate at this location.": "इस जगह पर आपका कोई गेट नहीं है।",
  "How do you know, and why was there no scan?": "आपको कैसे पता है, और स्कैन क्यों नहीं हुआ?",
  "Say how you know.": "लिखें कि आपको कैसे पता है।",

  // The phone app: lists
  "What happened": "क्या हुआ",
  All: "सभी",
  "Loading activity": "गतिविधि लोड हो रही है",
  "Nothing has happened yet.": "अभी तक कुछ नहीं हुआ है।",
  "Somebody unknown": "कोई अनजान व्यक्ति",
  "Reason: {reason}": "कारण: {reason}",
  "No visitor is inside.": "कोई विज़िटर अंदर नहीं है।",
  "Visits {name}": "{name} से मिलना है",
  "visits {name}": "{name} से मिलना है",
  "Should have left": "अब तक बाहर जाना था",
  "Should have left by {time}": "{time} तक बाहर जाना था",

  // The phone app: an emergency
  "{visitors} inside at {time}. Employees are not on this list.":
    "{time} पर {visitors} अंदर। इस सूची में कर्मचारी नहीं हैं।",
  "1 visitor": "1 विज़िटर",
  "{number} visitors": "{number} विज़िटर",
  "1 employee": "1 कर्मचारी",
  "{number} employees": "{number} कर्मचारी",
  "{staff} and {visitors}": "{staff} और {visitors}",
  "This list is no longer up to date, because GatePass can’t be reached. People may have come or left since the time below.":
    "यह सूची अब ताज़ा नहीं है, क्योंकि GatePass से संपर्क नहीं हो पा रहा। नीचे लिखे समय के बाद लोग आए या गए हो सकते हैं।",
  "Latest alert": "पिछला अलर्ट",
  "{time}, sent by {name} to {people}": "{time}, भेजने वाले: {name}, किन्हें: {people}",
  "Send alert": "अलर्ट भेजें",
  "Send an alert": "अलर्ट भेजें",
  "Everybody who works at the location, everybody with a visitor there and the visitors inside get it in the app, by email and by text message. It does not call the fire brigade or the police.":
    "यह उस जगह काम करने वाले सभी लोगों को, जिनसे कोई मिलने आया है उन्हें और अंदर मौजूद विज़िटर को ऐप, ईमेल और SMS से मिलेगा। इससे फ़ायर ब्रिगेड या पुलिस को फ़ोन नहीं जाता।",
  "What it is": "किस बारे में है",
  "All clear": "खतरा टल गया",
  "Loading locations": "जगहें लोड हो रही हैं",
  "What to do": "क्या करना है",
  "It shows on locked phones, so name no visitor.":
    "यह लॉक फ़ोन पर भी दिखता है, इसलिए किसी विज़िटर का नाम न लिखें।",
  "Choose the location first.": "पहले जगह चुनें।",
  "Leave the building now by the nearest exit and go to the assembly point. Do not use the lifts.":
    "सबसे पास के दरवाज़े से अभी इमारत से बाहर निकलें और इकट्ठा होने की जगह पर जाएँ। लिफ़्ट का इस्तेमाल न करें।",
  "The emergency is over. You can go back in.": "आपातकाल खत्म हो गया है। अब वापस अंदर जाने की अनुमति है।",
} as const;

export const hi = { ...fromServer, ...fromTheApps };
