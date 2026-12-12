# Hylla component for the Kobo Libra H2O

## Decision

Use the optional reader component for Wi-Fi sync. Keep the existing USB workflow. Leave
the Kobo Store address, built-in **Sync** action and database unchanged.
The [project specification](PROJECT_SPECS.md#wi-fi-support) defines the release requirements.
This report records prototype results and remaining hardware checks.

The [proxy test](KOBO_WIFI.md) showed two limits. The Store stopped working
when the proxy stopped. Removing a local download did not produce an
identifiable file removal report. A separate reader action can avoid both
dependencies for files in the Hylla folder.

## Evidence

- The connected Libra H2O reported firmware 4.38.23852. The original Store
  address and the Hylla folder marker were present. There was no
  `.adds/nm` directory. The initial feasibility checks were read-only.
- A temporary Go 1.27.5 program built for Linux ARMv7 with CGO disabled.
  The stripped, statically linked executable was 5.6 MiB. The Mac version
  recognized one managed file in the mounted Hylla directory. It rejected a
  test folder without the marker and ignored unrelated and partial files.
- On the Mac, the program streamed the generated 11,293-byte KEPUB from a
  local HTTPS test server and verified its SHA-256 digest. The hardware
  results below cover inventory and the separate Wi-Fi transfer test.
- The [Linux device description](https://github.com/torvalds/linux/blob/master/arch/arm/boot/dts/nxp/imx/imx6sll-kobo-librah2o.dts)
  identifies the processor family. [Go supports Linux ARMv7](https://go.dev/wiki/GoArm)
  and [requires Linux 3.2 or later](https://go.dev/wiki/MinimumRequirements).
  [Cobalt](https://github.com/BandarLabs/Cobalt/blob/main/docs/DEVICES.md)
  reports kernel 4.1.15 on another Libra H2O with firmware 4.38.23697.
  The ARM program ran on our reader. We did not measure its kernel version.

## Hardware test log

We verified the configuration backup and checked for pending updates.
The [NickelMenu v0.6.0 package](https://github.com/pgaskin/NickelMenu/releases/tag/v0.6.0)
matched the SHA-256 digest in the release metadata. We verified the copy
on the reader before ejection. After restart, the user confirmed that
NickelMenu appeared. The original Kobo Store address remained active.

The read-only test compares the number of managed files and an HMAC of
their sorted file names with a USB snapshot. It uses a temporary pairing
key and a dedicated HTTPS certificate. No book contents or names go
over the network. The Mac simulation detected matching and changed file
lists. The USB snapshot contained one Hylla book. We verified the copies
of the ARM program at `.adds/hylla-test/check` and the menu entry at
`.adds/nm/hylla-menu` on the Libra H2O. The test uses a temporary Mac
receiver. It does not change the Kobo database or transfer books.

**Inventory check passed on firmware 4.38.23852.** The reader reported
one managed file. The Mac receiver confirmed that the count and the file
name verification code matched the USB snapshot over HTTPS. This checks
file names only. It does not verify book contents or library entries.
**Normal sync and Store access passed.** With the Mac receiver stopped,
the user confirmed that the built-in Sync action and Kobo Store both
worked. NickelMenu and the read-only helper remained installed. The reader
used the original Kobo service settings.

### One-book transfer test

The test uses **Hylla Transfer Test**, a generated 11,292-byte KEPUB
with a different ID from the earlier Store proxy test. The Mac recorded
one existing Hylla book over USB. We verified the ARM program at
`.adds/hylla-test/transfer` and the separate menu file at
`.adds/nm/hylla-transfer`. The sample book was not copied over USB.

1. Connect the reader and Mac to the same Wi-Fi network. Start the test
   server on the Mac before you disconnect USB so it can record the inventory.
2. Disconnect USB after ejection. Select **NickelMenu → Hylla - Transfer test**.
   The helper checks the folder marker, file size and SHA-256 digest.
   It also checks the saved file before it reports success to the Mac.
3. Wait for **Verified**. Select **NickelMenu → Hylla - Refresh books**.
   Check **My Books** for the test title. Open the book. Check the original book.
4. Repeat the transfer. Check that the reader skips the existing file.
   After manual removal, repeat the check without a new transfer request.

The Mac simulation rejected damaged or incomplete data and an occupied
destination. It skipped a second download and reported the removed file
without downloading it again. The test uses a six-second network timeout
for this small sample. Larger transfers need an asynchronous action.

**Wi-Fi file transfer passed on firmware 4.38.23852.** The server sent
11,292 bytes. The Kobo verified the stored KEPUB and confirmed that the
other managed file names matched the USB snapshot. The user confirmed
that the Kobo imported **Hylla Transfer Test** and opened it in the
standard reader.

**Duplicate prevention passed.** On the second run, the reader reported
that the test book was already present. It verified the file again.
The server received the inventory report and sent no second copy.
The other managed file names still matched the USB snapshot.

**Manual removal detection passed.** After the user removed the sample,
the next inventory report confirmed that the file was absent. The Mac
had no pending transfer and sent no replacement. The other managed file
names still matched the USB snapshot. Detection requires a new scan.

### Remote removal test

The updated test helper accepts a removal request only for the fixed ID
and SHA-256 digest of **Hylla Transfer Test**. The Mac waits for a verified
transfer report before it can request removal. The reader checks the folder
marker and sample contents again before removal. The inventory comparison
now includes the contents of the other managed files. The USB snapshot
contained one existing book and no test sample.

The Mac simulation passed the transfer, repeat, removal and subsequent scan
checks. The helper refused removal for an invalid command, a missing folder
marker, a changed sample or a conflicting plain EPUB with the same ID.

1. Run **Hylla - Transfer test**, then **Hylla - Refresh books**.
2. Confirm that the sample appears in **My Books**. Queue removal on the Mac.
3. Run **Hylla - Transfer test** again. Check the report on the Mac.
4. Run **Hylla - Refresh books**. Confirm that the sample disappears
   and the original USB book still opens.

**Remote removal passed on firmware 4.38.23852.** The Mac sent the removal
request. The Kobo reported the sample file absent. The user confirmed that
the entry disappeared from **My Books**. The original USB book's file name
and contents matched the USB snapshot. The user opened the original USB
book after removal. The USB compatibility check passed for this test.

## Planned operation

1. Pair the reader with Hylla over USB. Install a dedicated menu entry and
   the helper in `.adds/hylla`. Store the desktop address, a pinned server
   certificate and a revocable pairing key. Do not copy Kobo credentials.
2. Open Hylla on the computer. Connect the reader to the same network and
   select **Sync with Hylla**. The reader initiates the connection. It needs
   no listening network port or permanent process. If the computer is
   unavailable, exit without changing files. Normal Store requests still go to Kobo.
3. Verify the existing `Hylla/.hylla` marker. Report only regular files with
   canonical book IDs and supported suffixes. Reuse the naming rules in
   [files.go](../internal/kobo/files.go) and [kepub.go](../internal/kobo/kepub.go).
   Keep conversion on the computer. Map plain EPUB and KEPUB to the same ID.
4. Apply explicit queued operations. Use a temporary file, verify size and
   digest, then publish the complete file. Never delete on the basis of an
   empty response or an absent entry. Keep USB-only files protected. Track
   Wi-Fi file ownership and verify the ID and digest before deletion.
5. Scan again and report file presence and time. A missing file after a
   manual removal must not trigger an automatic download. Display the last
   observation until the next scan. This cannot establish a full inventory
   of Store purchases or books outside the managed directory.
6. Prompt the user to select **Refresh books** after a file change.
   File presence and a visible library entry
   are separate checks. Test how removal affects the entry and annotations.

## Menu and import

[NickelMenu](https://pgaskin.net/NickelMenu/) can add an item to the standard
interface. Its [action reference](https://github.com/pgaskin/NickelMenu/blob/master/res/doc)
limits a waiting command to less than ten seconds. Wi-Fi connection is
asynchronous. Use a background command for the transfer. Do not start a
rescan immediately after starting that command.

The prototype used separate **Hylla - Transfer test** and **Hylla - Refresh books**
actions. The planned labels are **Sync with Hylla** and **Refresh books**.
Wait for the desktop to confirm transfer completion before import.
[KoboFileServer](https://github.com/tylpk1216/kobofileserver) uses a similar
two-action workflow. If one action is essential, evaluate
[NickelDBus](https://shermp.github.io/NickelDBus/) to request a rescan and
wait for completion. It requires another reader modification.

## Hardware test and recovery checklist

NickelMenu changes the reader software. Its published test range ends at
4.31.19086. The prototype passed the core tests on 4.38.23852. Check again
after firmware updates. Do not install an update package over a pending one.

1. With approval, back up the reader configuration and any existing menu
   files. Install NickelMenu over USB and verify normal startup and Store access.
2. Run a read-only helper. Compare its file count and IDs with USB inspection.
   Test cancellation, unavailable Wi-Fi, an unavailable Mac and a wrong peer.
3. Transfer a disposable KEPUB. Test sleep and interrupted transfer before
   rescan. Verify the title, cover, opening, and no duplicates on repeat sync.
4. Test manual removal followed by a scan. Send the sample again. Request
   remote removal and check the rescan. Verify that a USB-only book remains.
5. Quit Hylla and turn off the Mac. Check the Store and normal Kobo sync.
6. Remove only the Hylla menu file, helper and pairing data. Revoke the
   pairing key. Preserve the books. If NickelMenu was installed only for
   this test, follow its documented uninstall procedure. Create
   `.adds/nm/uninstall` and reboot. Verify normal USB and Store operation.
