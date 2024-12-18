# Technical Specification Document

## Overview

This document outlines the technical specifications for a Go-based application designed to handle drawing tarot cards and broadcasting updates to connected users via Server-Sent Events (SSE).

## Technologies

### Backend
- **Language**: Go
  - Chosen for its performance and efficient concurrency handling.
- **Excel File Handling**: Excelize Library
  - Used to read and parse the deck of cards from an Excel file.

### Real-Time Communication
- **Server-Sent Events (SSE)**
  - Used for unidirectional, server-to-client updates.
  - Simpler than WebSockets, suitable for broadcasting new card draws.

### Web Server
- **net/http**
  - Utilized for handling HTTP requests and managing SSE connections.

### Concurrency
- **Goroutines**
  - Employed to handle multiple client connections and operations concurrently.

### Data Storage
- **SQLite**
  - Used for persistent storage of sessions and spreads.
  - Ensures data is retained across server restarts and provides a lightweight database solution.
- **In-Memory Storage**
  - Used to temporarily store the state of drawn cards for quick access.

### Frontend
- **HTML/CSS/JavaScript**
  - Used to develop the user interface for displaying cards and handling real-time updates.
- **JavaScript EventSource API**
  - Facilitates receiving updates from the server via SSE.

### Command-Line Interface (CLI)
- **Cobra Library**
  - Used to create a set of server UI commands for managing play events.
  - Commands include `draw-card`, `shuffle-deck`, `switch-cards-deck`, etc.

### Deployment
- **Docker**
  - Used to containerize the application for consistent deployment and scalability.
- **Nginx**
  - Acts as a reverse proxy to handle TLS and user authentication, as well as manage load balancing and static content delivery.

## Data Structures

### Deck
- **Card ID**: Unique identifier for each card.
- **Card Name**: The name of the card.
- **Text-Normal**: Description of the card in its normal position.
- **Text-Reversed**: Description of the card in its reversed position.
- **Image URL**: URL to the card's image.

### Spread
- **Array of Drawn Cards**: Each drawn card includes:
  - **Card ID**: Unique identifier for each card.
  - **Card Name**: The name of the card.
  - **Text-Normal**: Description of the card in its normal position.
  - **Text-Reversed**: Description of the card in its reversed position.
  - **Image URL**: URL to the card's image.
  - **Drawn Position**: Indicates if the card was drawn in a normal or reversed position.
  - **Drawn By**: The user who drew the card.
  - **Question**: The question posed by the user drawing the card.
  - **Sequence ID**: Identifier for the order of the card in the spread.

## Architecture

1. **Client-Server Model**: The application follows a client-server architecture where the server handles card drawing logic and broadcasts updates to clients.
2. **SSE for Real-Time Updates**: SSE is used to push updates to clients whenever a new card is drawn.
3. **In-Memory State Management**: The server maintains the state of drawn cards in memory for quick access and updates.

## Security and Authentication

- **TLS and User Authentication**: Managed by an Nginx reverse proxy, ensuring secure connections and user management without burdening the Go application.

## Conclusion

This specification provides a comprehensive overview of the technologies and architecture for the tarot card application. The use of Go, SSE, and Docker ensures a robust, scalable, and efficient system capable of handling real-time updates and multiple client connections.
