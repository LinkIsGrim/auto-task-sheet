# Sniffer
Repeatedly check [Blackout's website](https://equipeblackout.com/?q=selgin) for new tasks, read the data and POST to the API server. 

Probably going to be a mess of hacked together bash & python scripts with a Go gRPC client.
Will absolutely need to use OCR to extract the data.

Probably https://github.com/tesseract-ocr/tesseract and https://github.com/otiai10/gosseract for OCR, bash/python for getting the tasks from the website.

Need to figure out how to print the tasks to PDF. This will be a bitch and a half and an RPA agent would probably be best (Meta pls sponsor). Though maybe some there's some magic possible.

Archives of the website are available in the Wayback Machine. Sample task data containing most cases we'll need to handle are in [sample_data](./sample_data).

An archive of a task posting can be found [here](http://web.archive.org/web/20230929023751/http://equipeblackout.com/?q=tarefas&g=31d6c2b0ccd3fa86f23d92dd6f2a846b), another one (with multiple tasks posted at the bottom) [here](http://web.archive.org/web/20240712200347/http://equipeblackout.com/?q=tarefas&g=37357d1de48b94eb212bd0aaf703e001).

More valid archives:
- http://web.archive.org/web/20240915204522/http://equipeblackout.com/?q=tarefas&g=52bc491222fa86cf3ddefa875782df21
- http://web.archive.org/web/20240712200347/http://equipeblackout.com/?q=tarefas&g=37357d1de48b94eb212bd0aaf703e001
- http://web.archive.org/web/20240915192653/http://equipeblackout.com/?q=tarefas&g=0f9546e9f17323633d47798635aceb88

# API Server
CRUD for tasks on the database and time-keeping.

# Web
Web interface replicating [this spreadsheet](https://docs.google.com/spreadsheets/d/1otzDgYzDyvvyDP3mawFCKXXZY6QdEreKPAb09arD6cQ/edit?usp=sharing) and interacting with the API server.

# Constraints
- All database interactions MUST go through the API server.
- Changes should NOT be made live through the web interface. An apply/save button should be clicked before any RPC is made.
- Tasks should be tracked by UUID on the backend, not their number. This prevents accidental overwrites from state loss or doubled posting of tasks outside of our control. As a bonus, we'll get to keep any fuckups Blackout made automatically.
- Website MUST be capable of live updates without refreshing.
- Website MUST display live time.
- Time displayed by the website MUST be provided by the API server.
- API server should use a Brazilian NTP server for time tracking.
- All times should be UTC and converted locally to browser time. Using Unix times accomplishes this cleanly.

# Nice to have
- Containerized deployment for each component.
- Shadow table with Change Data Capture (might need to use MSSQL?).
- Single docker-compose file for deploying everything at once.
- Deleting tasks should require textbox confirmation by typing the task number and clicking delete (similar to what GitHub does for deleting a repository).

# MVP
- A functional, not pretty, web interface capable of creating and listing tasks by interacting with the API server. No live refresh is needed at this stage. No sniffer is needed at this stage.
