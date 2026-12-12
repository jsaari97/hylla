# Kobo Store proxy experiment

**Historical test only.** Hylla uses the [reader component design](PROJECT_SPECS.md#wi-fi-support).
Keep the original Kobo service settings for that design. See the
[component test results](KOBO_COMPONENT.md) for the current hardware evidence.
The procedure below reproduces the earlier proxy experiment.

The command runs separately from Hylla. It serves one generated book.
It does not read your library or change the reader configuration.

**Caution.** The test changes the reader's sync address. Kobo services can stop.
Use a trusted private network. The reader can send account data over unencrypted
HTTP. With `-store`, the server forwards reader requests to Kobo over HTTPS.
This can include account headers and changes to your Kobo library. Do not sign in again
during this test. If the reader requests a new sign-in, restore the address.

## Preparation

1. Check normal sync and Kobo Store access. Record the reader model and firmware.
2. Connect the reader by USB. Copy `.kobo/Kobo/Kobo eReader.conf` to a
   private folder on the computer. Verify the copy. Keep it outside the repository.
3. Start the server from the project directory. Replace the example address
   with the computer's Wi-Fi IPv4 address. Keep that address for the full test.

   ```sh
   go run ./cmd/kobo-probe -listen 192.168.1.20:8787 -store
   ```

4. In the reader configuration, find `[OneStoreServices]`. Replace only the
   `api_endpoint` line with the complete line from the terminal.
   If the setting is missing or ambiguous, stop before making changes.
   Each server start generates a new private URL.
5. Eject the reader. Connect it to the same network as the computer.

## Store proxy test

The proxy is off by default. Use `-store` for the second hardware test.
Omit it to repeat the original experiment. Do not use `-resources` with `-store`.
The server gets the current service settings from Kobo. It redirects Store
GET requests and forwards other API requests to Kobo over HTTPS. It combines
the Store sync results with the sample book changes. It returns the original
Kobo sync token. It keeps a digest of the latest token in memory for one reader.
If the token is absent or the server restarts, the sample can appear again.

1. Press **Sync**. Check the sample book and an existing Kobo purchase, if available.
2. Repeat sync. Check for duplicate entries and unexpected downloads.
3. Open the Store. Search for a book and open its product page.
4. Stop the server. Repeat the Store check. Restore the original settings over USB.
5. Check Store access and sync after restoration.

On the Libra H2O with firmware 4.38.23852, the sample appeared and the
Store opened with the proxy running. Kobo returned HTTP 200 for initialization
and library sync. The response contained no Store changes. The first sync
did not request the sample file. The reader requested the file once when
the user opened the book. The next sync returned the previous Kobo token
and did not request the file again. The proxy sent the removal request on
the following sync. The user confirmed that the book disappeared from the
library. When the proxy stopped, the Store displayed “Network error” with
the test address still active. Purchased book sync remains unverified.

After the proxy test, we restored the sync address and three image settings.
All settings in `[OneStoreServices]` matched the backup. No test URLs remained.
The user confirmed that normal sync and Store access both worked after restoration.

## Separate Store and library addresses

Start the proxy with `-store`. Keep the original `api_endpoint` setting.
For this experiment only, add `library_sync` under `[OneStoreServices]`.
Use the private server URL with `/v1/library/sync` appended.
Check whether the reader contacts the local server when the user presses
**Sync**. Check Store access separately. Reconnect over USB and check
whether the reader retained the added setting. Restore the original settings.

On the Libra H2O with firmware 4.38.23852, the Store opened and the test
book did not appear. The reader retained the separate `library_sync` setting
but sent no requests to Hylla. This setting alone did not enable local sync.
We removed it before the download status test.

## Download status test

Use the Store proxy. Compare the requests at three points.

1. Sync when the test book appears in **My Books**.
2. Open the book. Return to **My Books** and sync.
3. Select **Remove download** and sync. Check for the **Download** label.

The server checks sync header and query names for possible inventory fields.
It checks the sample book's state updates for download indicators. It reports
known field names and Boolean file indicators. It discards the sample reading
progress after it acknowledges the update. A bookmark is insufficient evidence
of a local file. If no file indicator appears, record the result as unknown.

On the Libra H2O with firmware 4.38.23852, the sample appeared before
download. The reader sent a bookmark, statistics and status information
without requesting the book file. The state update had no download indicator.
Before and after the download, the only matching sync field was
`DownloadUrlFilter`. The reader requested the metadata and the KEPUB once
when the user opened the book. The next sync gave no confirmation that
the file was on the reader.

After **Remove download**, the entry remained visible without a local file.
The next sync again contained `DownloadUrlFilter`. The reader sent no DELETE,
sample state update, or file request. On this firmware, the observed Wi-Fi
requests cannot distinguish a downloaded copy from a listing alone. Show
the last download request separately from confirmed file presence.

## Original test sequence and results without the proxy

Enter each command in the server terminal. Press **Sync** on the reader
after each change. Record what you see on the reader and in the terminal.

| Test | Procedure and checks | Result |
|---|---|---|
| First sync | Press **Sync**. Find **Hylla Wi-Fi Test** by **Hylla**. Check for three horizontal bars on the cover. Open the book and read the test page. | Libra H2O, firmware 4.38.23852. The book appeared and opened. Cover and author checks pending. |
| Repeat | Sync again. Check for a second download request and duplicate entries. | The reader returned the sync token. The server reported no changes. The reader did not request the file again. Duplicate entry check pending. |
| Inventory | Compare library requests with known Wi-Fi, USB, and purchased titles. Record any limits on identification. | Wi-Fi file status unknown after manual removal. USB and purchased title checks pending. |
| Manual removal | Select **Remove download** on the reader. Sync again. | The entry stayed in **My Books** with the label **Download**. No DELETE or new download request. Library PUT requests occurred before and after removal. Their contents are unknown. Removal detection remains unconfirmed. |
| Download again | Enter `send`, sync, then open the book. | The new offer left the **Download** label unchanged. When the user opened the book, the reader requested metadata, downloaded the file, and opened it. |
| Remote removal | Enter `remove` and sync after the book opens. Repeat sync. | The entry disappeared from **My Books**. The next sync returned no changes. The entry stayed absent. File deletion remains unverified. |
| USB | Export the sample with the command below. Import it into Hylla and send it by USB. Eject, enter `send`, and sync. Check for duplicates. Enter `remove` and sync. Check that the USB copy still opens. | Pending |
| Store | Check Store access and purchased book sync with the server running. Stop it with Ctrl-C and repeat. | The Store showed “Network error” with the test server running and stopped. The running server received an unsupported products request. The test address was active in both cases. Purchased book sync remains unverified. |
| Recovery | Restore the service settings. Check normal sync, Store access, and USB transfer. | Verified the original sync address and nine other service settings on disk. No test URLs remained. The Store opened and normal sync completed without an error. The USB transfer check remains pending. |

Export the sample in a second terminal. Use a new file name.

```sh
go run ./cmd/kobo-probe -export "$TMPDIR/Hylla-test.epub"
```

Use `hold` to stop offers without requesting removal. A DELETE for the
sample also stops offers. The server keeps this state until it stops.

A returned sync token indicates receipt of a change list. A download request alone
does not confirm that the book is on the reader. The log shows route patterns
and request sizes. It excludes account data, request bodies, and query values.
An unidentified library request cannot establish a full inventory.
Record an inconclusive result if the evidence is insufficient.

## Restoration after every test, including a failed test

1. Stop the server. Reconnect the reader by USB.
2. Compare `[OneStoreServices]` with the backup. Restore `api_endpoint` and
   any other settings the test changed. The Libra H2O also saved the test
   address in `image_host`, `image_url_template`, and `image_url_quality_template`.
   Preserve unrelated changes. Verify the restored values against the backup.
   Check that no test URLs remain.
3. Eject the reader. Complete the recovery checks in the table.
4. Record results for each firmware version before you start phase 2.

## Protocol references

For a retry, set `HYLLA_PROBE_KEY` to the last path segment of the private
test URL. Use the same address and port. The server resets its sync state.
The optional `-resources` flag loads a JSON object of Kobo service settings.
Use only a verified file. These settings can direct the reader to other servers.
The probe overrides the local library and image addresses.

On the Kobo Libra H2O with firmware 4.38.23852, the initial test and the
first retry both stopped after initialization. The reader displayed
“Sync failed. Please try again.” No library sync request reached the server.

The next retry used the [Grimmory service map](https://github.com/grimmory-tools/grimmory/blob/1dcbcceae454f667ca4ea6beb1ae4cdbe1881542/backend/src/main/resources/kobo/resources.json).
Keep only HTTPS URLs on Kobo subdomains (`.kobo.com` and `.kobobooks.com`),
the strings `True` and `False`, and the two values `www.kobo.com` and
`www.kobo.com/{region}/{language}`. This gave 173 settings before local overrides.
The reader requested the library, cover, metadata, and KEPUB. Some other
requests returned HTTP 404. The test did not isolate which setting was necessary.

The experiment uses the [Calibre-Web Kobo routes](https://github.com/janeczku/calibre-web/blob/master/cps/kobo.py)
and [sync token handling](https://github.com/janeczku/calibre-web/blob/master/cps/services/SyncToken.py)
as references. The command implements a subset of the unofficial API.
