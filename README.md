> I'd like to write a golang IMAP server. 1) Open access, without password  2) no message is served, empty  3) when you save a draft into Drafts folder, the subject and content will be append to journal.org file directly. for example  Subject: 我写了一个程序 content: 程序的内容是.  will be appended to Journal.org in the same directory as '**** [2026-06-11 Thu 09:11] 我写了一个程序\n程序的内容是\n**** [2026-06-11 Thu 09:11] 另外一件事\n'.   no message is served - is for privacy purpose. this program will be listening for all connection from the internet. I don't want it to be attacked.


video demo: <https://youtu.be/aaM1EI4zFbk>
