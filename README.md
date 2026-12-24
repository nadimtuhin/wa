# wa

List, read and send WhatsApp messages from the terminal, through the WhatsApp desktop app already on your Mac. No QR code, no extra linked device, no unofficial API client.

```sh
wa list --unread
wa read "Family" --limit 10
wa send "Rahim" "On my way"
wa send +8801700000001 "Hello" --dry-run
```

`list` and `read` take `--json`. A chat is its exact name, a phone number with country code, or a JID from `wa list --json`.

## Install

Needs macOS, the [WhatsApp desktop app](https://www.whatsapp.com/download) (logged in), Go and the Xcode command line tools.

```sh
go install github.com/nadimtuhin/wa@latest
```

Give your terminal two permissions in System Settings > Privacy & Security:

- **Full Disk Access**, if `wa` cannot open the database
- **Accessibility**, for `send`

## How it works

- `list` and `read` open WhatsApp's local SQLite files read-only. The app is not touched and nothing is marked as read.
- `send` drives the app in the background through macOS Accessibility, then checks WhatsApp's database to confirm the message.

## Lock

`wa` asks for Touch ID or your Mac password: once per 5 minutes for `list`, `read` and `--dry-run`, and for every `send`. The prompt shows the recipient as you typed it and the start of the message; to see whose JID or number it is, use `--dry-run` first. An approved read opens reading for every program that runs `wa` as you, not only the terminal that asked.

This is on by default, so scripts, agents and SSH sessions need you at the Mac. `wa lock off` turns it off after asking once more; `wa lock on` turns it back on and locks reading at once.

It guards the `wa` command, not your messages. Any program running as you, with access to the files, can still read WhatsApp's unencrypted database or change the lock's files in `~/Library/Application Support/wa`.

## Before a message goes out

- Partial names never pick a recipient; they only print suggestions.
- It refuses if there is an unsent draft in that chat or the one on screen, a dialog is open, or a group shares its name with another chat or contact.
- It checks the open chat's name and the exact text right before pressing Send.

Exit codes: `0` sent, or queued if WhatsApp is offline (the output says which), `1` nothing was sent, `2` may have been sent, so check before resending.

## Limits

- Text only, and only to chats that already exist.
- Leave the WhatsApp window alone during a send (about 5 seconds, longer for a chat far down the list).
- Groups, AI chats and hidden numbers are opened from the chat list, so archived chats and chats hidden by a list filter cannot be sent to.
- Sending opens the chat, which marks it as read.
- A reply you started but did not finish in that chat is not detected.
- A one-to-one chat whose number WhatsApp hides is matched by the name it shows, even if that name looks like a phone number.
- Sending to a group has been tested up to opening the right group; the full send was tested in a one-to-one chat.
- It relies on WhatsApp's private database layout and window structure, so an app update can break it. Tested with WhatsApp 26.49.75, in English, on macOS 27.

Not affiliated with WhatsApp or Meta. Use it for your own account, and follow WhatsApp's terms.

MIT licensed.
