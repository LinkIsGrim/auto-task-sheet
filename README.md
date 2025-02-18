# Sniffer
Repeatedly check [Blackout's website](https://equipeblackout.com/?q=selgin) for new tasks, read the data and POST to the API server. 

Probably going to be a mess of hacked together bash & python scripts with a Go gRPC client.
Will absolutely need to use OCR to extract the data.

Archives of the website are available in the Wayback Machine. Sample task data containing most cases we'll need to handle are in [sample_data](./sample_data).

# API Server
CRUD for tasks on the database and time-keeping.

# Web
Web interface replicating [this spreadsheet](https://docs.google.com/spreadsheets/d/1otzDgYzDyvvyDP3mawFCKXXZY6QdEreKPAb09arD6cQ/edit?usp=sharing) and interacting with the API server.

# Constraints
- All database interactions MUST go through the API server.
- Tasks should be tracked by UUID on the backend, not their number. This prevents accidental overwrites from state loss or doubled posting of tasks outside of our control. As a bonus, we'll get to keep any fuckups Blackout made automatically.
- Website MUST be capable of live updates without refreshing.
- Website MUST display live time.
- Time displayed by the website should be provided by the API server.
- API server should use a Brazilian NTP server for time tracking.

# Nice to have
- Containerized deployment for each component.
- Single docker-compose file for deploying everything at once.
