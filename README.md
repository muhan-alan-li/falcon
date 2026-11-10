# Budget

A personal budgeting app. Workers pull transactions from my accounts, a database stores them, and a web client shows and manages the budget.

## Architecture

| Part | Role |
| --- | --- |
| Workers | Pull account data on a schedule and write it to the database. |
| Database | Stores accounts, transactions, and budget data. |
| Client | Web app to view and edit the budget. |

Data flows one way: workers → database → client. The client reads and writes through an API, not directly to the database.

## Repository layout

```
workers/   Data ingestion jobs
db/        Schema and migrations
client/    Web app
```

> The layout is a plan. Folders are added as each part is built.

## Status

Early development. Nothing is deployed yet.

## Getting started

Instructions come when the first component is in place.
