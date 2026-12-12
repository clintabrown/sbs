# Book transfers

A banking service holds money in accounts for the sellers it does business with. This context covers the service that holds that money and applies the book transfers a banking service instructs each day.

## Language

**Company**:
A banking service that uses the service to hold money in **Accounts** and instruct **Book transfers** between them.
_Avoid_: Tenant, client, customer, merchant, platform

**Account holder**:
A seller that does business with a **Company** and has money held in an **Account**.
_Avoid_: Customer, client, user, payee, seller

**Account**:
A single store of money within the service, identified by a 16-digit account number.
_Avoid_: Wallet, balance

**Book transfer**:
A single instruction to move money from one **Account** to another **Account** within the service.
_Avoid_: Transaction, payment, transfer, wire

**Transfer file**:
One day's set of **Book transfers**, supplied by a **Company** as a single file.
_Avoid_: Batch, upload, payment file

**Opening balance**:
The amount of money an **Account** holds when it is first loaded into the service. The service records it as a credit **Ledger entry** with transaction type `opening_balance`.
_Avoid_: Starting balance, initial deposit

**Value date**:
The day on which a **Transfer file** applies.
_Avoid_: Settlement date, processing date

**Ledger entry**:
The record of a single debit or credit made to an **Account**. Every **Book transfer** is recorded as two **Ledger entries**. An **Opening balance** is recorded as one credit **Ledger entry**.
_Avoid_: Journal entry, posting

**Transaction type**:
The classification of a **Ledger entry** by the event that made it: `book_transfer` for a **Book transfer** or `opening_balance` for an **Opening balance**.
_Avoid_: Entry type, kind, category

**Side**:
The classification of a **Ledger entry** on an **Account** as a debit or a credit. A debit decreases an **Account** balance. A credit increases the balance.
_Avoid_: Direction, type, kind, sign

**Direction**:
The flow or the impact of a **Book transfer**. It shows the sending **Account**, the receiving **Account** and the effect on each balance.
_Avoid_: Side, type, sign
