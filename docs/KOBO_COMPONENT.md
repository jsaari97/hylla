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

## Next session

**Phase 2.4 software tests passed. Next, start phase 2.5 hardware validation.**

Use the existing NickelMenu installation on the Libra H2O. Get approval
before installing the current ARMv7 reader and creating a new USB pairing.
Start with a battery-only inventory. Use a disposable book for transfers.

SQLite schema 6 stores requests, complete inventories, Wi-Fi receipts
and results per library and pairing. The desktop service and the test
server use the same paired sync code. The reader checks unconfirmed
operations without changing files. Paired sync now runs in the background.

The manual NickelMenu installation passed on the only available Kobo.
The new [USB setup command](#first-installation-without-nickelmenu)
passed tests in temporary folders. We accept the lack of a first installation
test on hardware as a test limitation. Keep NickelMenu on this reader.

### State after the last test

- The Libra H2O runs firmware 4.38.23852. NickelMenu v0.6.0 and the
  earlier test helpers and menu entries remain installed. Keep them.
- We removed the phase 2.2 Hylla component and revoked its Mac pairing.
  The test server is stopped. The original USB book, Kobo Store and
  normal sync still work. No reader action is pending.
- Use temporary reader folders for the missing NickelMenu case. Do not
  remove NickelMenu from this reader to simulate a first installation.
  To repeat the paired inventory test, follow the
  [existing NickelMenu procedure](#first-installation-with-an-existing-nickelmenu)
  and create a new pairing.

### Remaining phases

- **2.5 Hardware validation.** Repeat the [hardware checklist](#hardware-test-and-recovery-checklist)
  with the production build. Check long transfers, low storage, sleep,
  USB access and an unavailable Mac. Record the exact messages for Wi-Fi
  loss and revoked access. The automated test verified key rejection.
- **Phase 3.** Add desktop controls for setup, sync, disabling Wi-Fi,
  revocation and removal. See the [project specification](PROJECT_SPECS.md#wi-fi-support).

## Phase 2.4 — Background sync

Install or update the reader program and the Hylla menu together over USB.
The installer recognizes both earlier Hylla menu versions. It stops if the
menu contains other changes. The [NickelMenu action reference](https://github.com/pgaskin/NickelMenu/blob/v0.6.0/res/doc)
limits the wait for `cmd_output` to less than ten seconds. The new menu
uses `cmd_spawn` to start one sync in the background.

1. Select **Sync with Hylla** once. The initial message confirms launch only.
2. Select **Hylla sync status** to check progress or read the last result.
   Keep the Kobo awake. Do not connect USB or refresh books during sync.
3. After a successful transfer or removal, select **Refresh books**.
   If a sync stops before completion, sync again to check the file.

The worker locks a private temporary file for the pairing. A second menu
request cannot start another transfer while the lock is held. The lock
expires when the process exits. The file contains a signed status message.
A restart can clear the message. The Mac keeps the queue and results.

The paired reader allows 15 minutes per session. It allows up to two
minutes for the Mac to prepare the response. A network read or write
that stalls for 30 seconds stops the transfer. Each chunk gets a new
deadline. The phase 2.1 sample commands keep the seven-second limit.

**Local test results.** A simulated HTTPS transfer took 32 seconds.
The file matched the source. A second request reported the active sync.
A stalled read left no temporary book file. The menu actions still need
a test on the Libra H2O. To repeat the slow test, run this command.

```sh
HYLLA_SLOW_TEST=1 go test -count=1 ./cmd/hylla-reader -run TestMenuTransfer
```

### Sleep and USB access

Use battery power for paired sync. Keep the Kobo awake and disconnected
from USB. A charging cable also stops sync. The reader cannot reliably
distinguish a charger from a computer by battery status alone.

On Linux at `/mnt/onboard`, the worker checks the battery status and the
writable mount ID. It uses the [Kobo power status convention](https://github.com/koreader/koreader/blob/master/frontend/device/kobo/powerd.lua)
and requires `Discharging`. It compares [Linux boot and monotonic clocks](https://man7.org/linux/man-pages/man2/clock_gettime.2.html)
to detect more than 250 milliseconds of sleep after the reader wakes.
If the worker cannot verify these signals, it stops.

The worker checks every 250 milliseconds during network waits. It also
checks before file creation, publication, removal and result reports.
If the storage changes or the reader detects sleep or USB power, the
worker cancels the request. An accepted operation without a result stays
in the queue. Disconnect USB and select **Sync with Hylla** again.
The next scan checks the file before any retry.

The desktop service blocks USB book transfers during Wi-Fi requests.
It also rejects Wi-Fi requests during USB book transfers. These checks
cannot prevent the operating system from exporting the volume.
Do not connect USB during a transfer.

**Local simulations passed.** The tests interrupted a partial HTTPS
download during sleep, USB connection and folder replacement. The tests
also stopped publication and removal and preserved a replacement file.
The battery signal, mount ID and sleep detection still need verification
on the Libra H2O. First check a battery-only inventory. Then use a
disposable book for interruption tests.

### Low storage and an unavailable Mac

The reader requires space for two copies of the transfer file plus 1 MiB.
Some FAT drivers need a second copy to prevent replacement of an existing
file. The reader now shows a specific message if space is insufficient.

**Local tests passed.** The space check accepted the exact limit and
rejected one byte less. A simulated storage error interrupted a copy.
The reader removed the partial file and kept the existing USB book.
A second transfer succeeded.

The desktop test stopped the server and then simulated a server that did
not respond during the TLS handshake. It repeated both tests with a pending
send and a pending removal. The reader files, queue, inventory, results and
last successful sync time stayed unchanged. Both operations succeeded
after the server restarted. The tests used temporary folders and local
connections. They did not fill the Kobo or change its files.

## Phase 2.3 — Paired library sync

### Desktop service

Wi-Fi starts disabled. `EnableKoboWiFi` takes one existing pairing ID.
It requires an open library and uses the address and certificate from the
Mac pairing record. Each request requires authorization. The listener
uses the open library database. It does not open a second library.

`QueueKoboWiFi` accepts a pairing ID, a book ID and `send` or `remove`.
`CancelKoboWiFi` and `RetryKoboWiFi` take the pairing ID and a request ID.
`GetKoboWiFi` returns the session state, requests, last complete inventory,
last successful sync time and up to 20 recent results.

`DisableKoboWiFi` stops the listener. Pending requests stay in the library.
Shutdown stops the listener and waits for active handlers before closing
the database. The next session requires a new enable command. The desktop
controls are part of phase 3.

**Desktop service tests passed** with temporary libraries and a local
HTTPS connection. Tests covered a busy port, send, cancellation, removal,
revocation, shutdown during a request and isolation between libraries.
The tests did not change the Kobo.

### Command-line test

Close the library in the desktop app before the test. The server needs
exclusive access. Set `id` to the USB pairing ID and `root` to the library
folder. Start the server on the Mac.

```sh
go run ./cmd/inventory-server -paired "$id" -library "$root"
```

Use the current ARMv7 reader build. Older builds report inventory only.
Enter a command in the server terminal.

| Command | Action |
| --- | --- |
| `books` | Show book IDs and titles in the library. |
| `send BOOK_ID` | Queue an EPUB or PDF. The Mac converts an EPUB to KEPUB. |
| `remove BOOK_ID` | Queue removal of a verified Wi-Fi copy. |
| `list` | Show request IDs, book IDs and request states. |
| `results` | Show the last 20 results and request IDs. |
| `retry REQUEST_ID` | Queue a new send for a failed transfer if the last scan shows the book is absent. |
| `cancel REQUEST_ID` | Cancel a pending request. |

Select **Sync with Hylla** on the Kobo. Each session processes at most
one request. Check **Hylla sync status** before you refresh books.
If the server does not acknowledge
a result, the reader can repeat the same report once. The server accepts
an identical report without applying the old inventory a second time.

If a request remains accepted, select **Sync with Hylla** again. The
reader checks the file without changing it. For a send, the reader checks
the size and SHA-256 digest. A match confirms presence only. Without the
original receipt, Hylla cannot remove the copy over Wi-Fi. For a removal,
the reader checks that the file is absent. If the file remains, check
the result on the Mac before you request removal again.

Use `results` to find the failed request ID. Use `retry REQUEST_ID` only
for a failed send. Hylla never repeats a removal automatically. A failed
operation keeps the time of the previous successful sync.

The server acknowledges the scan
after SQLite saves the IDs and the scan time. An empty list means the
scan found no managed books. An invalid report or a failed save leaves
the previous inventory in place. Without `-library`, the server only logs
the inventory. Stop the server before you open the library in the app.

A scan cannot establish ownership. The storage code requires an accepted
send request, the size and SHA-256 digest from the offer, a receipt from
the reader and the book ID in the same scan. If a later scan omits the
book, the database discards its receipt. A removal requires a separate
request and the stored proof. The reader must verify the actual file
before deletion. The reader compares the digest and a receipt that
includes the file name, size, inode and modification time. The server
saves the result and the new inventory in one transaction.

**Local HTTPS tests passed** with temporary libraries and reader folders.
Tests covered EPUB conversion, PDF transfer, removal, cancellation, an
invalid key, manual deletion, USB copies and changed or replaced files.
Tests also covered a truncated download, lost commands, lost results,
lost acknowledgments and recovery after a restart. The new protocol
still needs a hardware test.

## Phase 2.1 — inventory and sample transfer

The inventory, verified sample transfer, repeat sync, manual removal
and remote removal tests passed on the Libra H2O. These tests use a
generated book with a fixed ID.

### Local inventory test

Run this test from the project directory. Keep the temporary pairing file
private. The test server creates a new key and certificate each time.
It refuses to overwrite a file. Its private key stays in memory.

In the first terminal, start the server. Copy the printed folder path.

```sh
testdir=$(mktemp -d)
echo "$testdir"
go run ./cmd/inventory-server -pairing "$testdir/pairing.json"
```

In a second terminal, set `testdir` to that path. Run these commands.

```sh
mkdir "$testdir/Hylla"
printf 'Hylla USB v1' > "$testdir/Hylla/.hylla"
touch "$testdir/Hylla/792ac999-2e6a-4daa-a49b-1e07b2af3759.kepub.epub"
go run ./cmd/hylla-reader -mount "$testdir" -pairing "$testdir/pairing.json"
```

Check that the server shows one ID. Stop the server with Ctrl-C.
The test server only prints IDs. It does not update the library.
The reader uses `/mnt/onboard` if you omit `-mount`. It sends a sorted
list of unique IDs. A failed scan sends no list.

The [shared file rules](../internal/kobo/managed/files.go) apply to USB and
Wi-Fi. The reader requires the exact folder marker. USB inspection can
also report a reader without a Hylla folder. The desktop does the
[KEPUB conversion](../internal/kobo/kepub.go). The [USB implementation
outside macOS](../internal/kobo/mount_other.go) cannot publish files on Linux.

Run `go test ./...` on the Mac. The tests compare the IDs from USB and
Wi-Fi. Build the reader command outside the repository.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o "$testdir/hylla-reader" ./cmd/hylla-reader
```

For a hardware test, start a new server with a new pairing file.
Use `-listen` with the Mac Wi-Fi address and port on a private network.
The default address only permits local tests. The earlier transfer test
used `nickel_misc:rescan_books_full`. A read-only scan needs no refresh.

### Phase 2.1 sample transfer

For a local test, use the inventory procedure with a new temporary folder.
Add `-send-sample` to the server command and `-receive-sample` to the reader
command. The server converts **Hylla Transfer 2.1** with the USB converter.
The reader checks the file size and SHA-256 digest before and after
publication. The server clears the request after a successful report.
The request exists only in memory. The test allows seven seconds for
the small sample. Large transfers need a background action.

The hardware test uses `.adds/hylla-send-21/reader`, a separate pairing
file in that folder and `.adds/nm/hylla-receive-21`.
Select **Hylla - Receive 2.1**. After **Verified**, select
**Hylla - Refresh books** and open the sample in **My Books**.
Repeat the receive action. Expect **No pending transfer**.
Check that the server received both IDs and sent the file only once.

**The first transfer passed on the Libra H2O with firmware 4.38.23852.**
The server sent the 2,117-byte KEPUB once. The reader reported **Verified**
and returned the original USB book ID and the sample ID. The user opened
**Hylla Transfer 2.1** on the Kobo.

**The repeat check passed.** The Kobo displayed **No pending transfer**.
The second report contained the same two book IDs. The server sent the
sample only once across both runs.

**The manual removal check passed.** The user removed the sample on the
Kobo. The next report contained only the original USB book ID. The server
did not send the sample again. We stopped the transfer test server.

### Phase 2.1 remote removal

Start a new test server with `-send-sample`. Use `-sync-sample` on the
reader. The hardware test uses `.adds/hylla-sync-21/reader`, its pairing
file and `.adds/nm/hylla-sync-21`. Leave USB disconnected during sync.

1. Select **Hylla - Sync 2.1**. Wait for **Verified**. Refresh the books
   and open **Hylla Transfer 2.1**. Return to **My Books**.
2. Check the transfer report on the Mac. Enter `remove` in the server
   terminal. Check for **Queued sample removal**.
3. Select **Hylla - Sync 2.1** again. Wait for **Sample removed**.
   Refresh the books. Check that the sample is absent and the original
   USB book opens. Compare the inventory with the initial USB record.

**Remote removal passed on the Libra H2O with firmware 4.38.23852.**
The reader verified the new Wi-Fi transfer and reported two book IDs.
After the explicit removal request, the reader reported **Sample removed**.
The only remaining ID matched the original USB inventory. The user
confirmed that the sample disappeared and the original book opened.
We stopped the test server. The test program and menu entry remain installed.

The server stores the transfer receipt in memory for one pairing.
An existing file cannot establish ownership. A complete inventory without
the sample clears ownership. The reader checks the sample ID, folder
marker, file type, size, SHA-256 digest and transfer receipt. The receipt
includes the file inode and modification time. A change to either value
can prevent removal, even if the contents are unchanged.

The server issues each removal request once. If the reply is lost, check
the next inventory. The server does not automatically repeat removal.
Persistent requests and recovery across restarts are pending.

### State after the inventory test

**Phase 2.1 inventory passed on the Libra H2O with firmware 4.38.23852.**
The Mac recorded one managed KEPUB over USB. After USB disconnection,
the server received two reports. Both contained only the same book ID
as the USB record. The user confirmed that **Hylla - Inventory 2.1**
displayed **Inventory accepted.** This test checked IDs only.

The inventory-only server is stopped. The reader still has `.adds/hylla-21/reader`,
`.adds/hylla-21/pairing.json` and `.adds/nm/hylla-inventory-21`.
Each temporary inventory server session requires a new pairing file.
NickelMenu and both earlier test helpers remain installed.
The [hardware log](#hardware-test-log) identifies their files. Check the
reader before replacing any files. Keep the original Store settings.

The phase 1 Go clients and Python receiver are outside Git and can expire
with local temporary storage. The test used a fixed address, temporary
credentials and a single sample ID. Generate new test credentials. Keep
private keys, pairing data, device backups and device-specific builds out
of Git. The earlier `cmd/kobo-probe` experiment implements the discontinued
Store proxy. Phase 2 must work from a clean checkout without that directory.

## Phase 2.2 — USB setup and pairing

NickelMenu is a third-party modification to the Kobo interface. Check
that the reader starts normally and NickelMenu opens before installation.
Connect one Kobo to the Mac with USB. Run the following command.

```sh
go run ./cmd/kobo-setup
```

The command does not change the reader. It checks the model and firmware,
the Hylla book folder if present, and the proposed installation paths
`.adds/hylla` and `.adds/nm/hylla`. It reports a possible update if it
finds `KoboRoot.tgz`, `upgrade` or `manifest.md5sum` in `.kobo`.
It also checks for a pending NickelMenu uninstall. A matching document
in `.adds/nm/doc` cannot establish the installed binary version.

To save a private backup of the menu files on the Mac, run this command.

```sh
go run ./cmd/kobo-setup -backup-menu
```

The command creates a new folder under
`~/Library/Application Support/Hylla/Kobo backups`. It verifies each copy.
It rejects links, subdirectories and backups larger than 32 MiB.
It excludes the Kobo account configuration, database and Hylla pairing
folders. Keep menu backups private because menu commands can contain
sensitive information.

**The USB checks and backup passed on the Libra H2O with firmware
4.38.23852.** The NickelMenu document matched the tested copy.
No update files or installation path conflicts were present. All 11 files
in the menu folder matched the backup. The test left the reader unchanged.

### First installation without NickelMenu

Use this procedure only on a Kobo Libra H2O with firmware 4.38.23852.
Check that NickelMenu is absent on the reader. A missing folder alone
cannot prove this. Run the USB check above. Continue only if the missing
NickelMenu folder is the only problem. Stop if the folder exists but
the document is missing or different.

Download `KoboRoot.tgz` from the [NickelMenu v0.6.0 release](https://github.com/pgaskin/NickelMenu/releases/tag/v0.6.0).
NickelMenu changes the Kobo interface at restart. The configuration backup
can contain account information. Keep it private. It cannot restore the firmware.
Use the following command only if you approve the modification and backup.

```sh
go run ./cmd/kobo-setup -stage-menu "$HOME/Downloads/KoboRoot.tgz" -approve-menu
```

Setup checks the SHA-256 digest against the release metadata stored in
the code. It saves and verifies a private copy of `.kobo/Kobo/Kobo eReader.conf`
in a new folder under `~/Library/Application Support/Hylla/Kobo backups`.
It checks for updates before copying and again before it renames the
verified temporary file to `.kobo/KoboRoot.tgz`. It cannot replace an
existing update. If the copy stops, a hidden `.part` file can remain.
Run the USB check again before another attempt.

After success, eject the Kobo and disconnect USB. Wait for the restart.
Check normal startup, open NickelMenu and open the Kobo Store. Stop if
any check fails. Only then reconnect USB and follow the procedure below.
The `-menu-confirmed` option confirms all three checks.

**Mac tests passed in temporary reader folders.** The release package
matched the expected digest. Tests covered a bad digest, an incomplete
copy, cancellation, pending updates, existing files and a second attempt.
To repeat the package test, set `HYLLA_TEST_NICKELMENU` to the downloaded
file path and run `go test -count=1 ./internal/kobo -run TestStageMenu`.
The earlier manual installation passed. We did not test the new command on a
reader without NickelMenu.

### First installation with an existing NickelMenu

Confirm normal startup. Open NickelMenu and the Kobo Store. Connect the reader
over USB. Use the trusted ARMv7 build from the local inventory procedure.
Check its SHA-256 digest. Set `reader` to the build path and `digest` to
the expected digest. Replace the example address with the private Wi-Fi
IPv4 address of the Mac. Keep the same address for this pairing.

```sh
go run ./cmd/kobo-setup -install "$reader" -sha256 "$digest" -address 192.168.1.20:8787 -menu-confirmed
```

The installer verifies the build and creates a new menu backup. It
adds `.adds/hylla/reader`, `.adds/hylla/pairing.json` and `.adds/nm/hylla`.
It creates the marked book folder if absent. Existing installation paths
stop a first installation. The setup command also reports this condition
after a successful installation.

Save the printed pairing ID. The Mac stores the certificate, private key
and a digest of the reader key in the Hylla application support folder.
The reader receives the server address, certificate and its own key.
The certificate expires after one year. Keep pairing files private.

Start the inventory test server with the pairing ID.

```sh
go run ./cmd/inventory-server -paired "$id"
```

Eject the Kobo and disconnect USB. Open the Wi-Fi settings on the Kobo.
Make sure Wi-Fi is on and the Kobo is connected to the same network as
the Mac. Select **Sync with Hylla**. Open **Hylla sync status** and
check for **Inventory accepted.** The paired test
server accepts inventory only. No book refresh is necessary. Stop the
server with Ctrl-C. The same pairing works after a server restart.

If an older menu shows **process exited with status 1**, check the Wi-Fi
connection and the Mac server first. This message does not identify the
cause. The current menu action does not turn on Wi-Fi.

To revoke access without USB, run `go run ./cmd/kobo-setup -revoke "$id"`.
This deletes the desktop record. The server checks authorization on each
request. Revocation leaves the reader files in place.

The installer passed the USB test on the Libra H2O. The Mac verified the
installed program, the original menu files and the original book. A local
inventory request with the installed pairing succeeded. With Wi-Fi off,
the Kobo reported exit status 1. After the user enabled Wi-Fi, the paired
reader sent the same single book ID as the USB record. The test passed
without a new pairing.

**The server restart test passed.** The Mac loaded the saved pairing.
With USB disconnected, the Kobo displayed **Inventory accepted**.
The server received the same book ID as before the restart.

**Revocation test.** We revoked the pairing on the Mac while the server
was running. The Kobo displayed exit status 1. The server accepted no
new inventory. The log did not record rejected requests, so it cannot
confirm the cause of the reader error. The automated test confirmed
that the running server rejected the revoked key. We stopped the server.

### USB updates and pairing restoration

Connect one Kobo with USB. Stop the paired server before you restore a
pairing. Use the same build and address checks as for first installation.
To update the reader program and Hylla menu while keeping the pairing, run

```sh
go run ./cmd/kobo-setup -update "$reader" -sha256 "$digest"
```

To restore a revoked pairing without changing the program, run

```sh
go run ./cmd/kobo-setup -restore -address 192.168.1.20:8787
```

Replace the example address with the Mac address. You can combine
both commands by adding `-restore -address 192.168.1.20:8787` to the
update command. Restoration creates a new key, certificate and pairing
ID. Use the new ID with `inventory-server -paired`. The old key stays
revoked. If the Mac still has an active pairing for the reader, revoke
that pairing before restoration.

Setup checks the installed program and menu, backs up the menu files,
and verifies each replacement. A modified Hylla menu stops the update.
If a later replacement fails, setup attempts to restore the previous
files. Keep USB connected until setup finishes. The rollback copies
are in memory and cannot recover from a power loss.

The new menu displays the reader's error message. A network error
does not establish that Wi-Fi is off. Check the Wi-Fi connection and
the server first. If Hylla refuses access, check the pairing. For a
certificate error, also check the clock on the reader.

**USB update and pairing restoration passed on the Libra H2O.** The
installed program matched the new build. The original book and other
menu files were unchanged. The Mac reported a refused connection with
the server stopped and sent the inventory after server startup. The
updated Kobo then sent the same single book ID over Wi-Fi with the
new pairing. The user reported success. The server log cannot confirm
which message the Kobo displayed with Wi-Fi off.

### USB removal of the Hylla component

Connect one Kobo to the Mac. Preview the files and pairing before removal.

```sh
go run ./cmd/kobo-setup -uninstall -dry-run
```

The preview makes no changes. To remove the component, run

```sh
go run ./cmd/kobo-setup -uninstall
```

Keep USB connected until the command finishes. Setup verifies the program
build information, menu text and pairing data. It backs up the menu files.
It removes the following files and their recognized macOS metadata.

- `.adds/nm/hylla`
- `.adds/hylla/reader`
- `.adds/hylla/pairing.json`

Setup revokes the matching pairing on this Mac. If no match exists, it
reports this condition. It cannot revoke access on another computer.
Setup keeps the program folder if it contains other files. It leaves
books, NickelMenu, unrelated menu entries and earlier test helpers in place.
If the installation is incomplete or a file is unrecognized, setup stops.
If removal or revocation fails, setup attempts to restore the files from
memory. A USB disconnection or power loss can prevent recovery.

The automated tests used a temporary reader folder and the ARMv7 build.
**The USB removal checks passed on the Libra H2O.** The program, pairing
file, menu file and their macOS metadata were absent after removal.
The Mac pairing was revoked. The original book passed its SHA-256 check.
All other menu files matched the backup. A second preview found no
installed component.

**The reader checks passed after USB removal.** The user confirmed that
**Sync with Hylla** and **Refresh books** were absent. NickelMenu and
the earlier **Hylla - Refresh books** test entry remained available.
The original USB book opened. The Kobo Store and normal Kobo sync worked.

## Phase 1 evidence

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
actions. The current menu has **Sync with Hylla**, **Hylla sync status**
and **Refresh books**.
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
