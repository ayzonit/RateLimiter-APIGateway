# Cloud Rate Limiter Platform

A reactive microservices-based system implementing an API Gateway with distributed rate limiting using Redis, Lua, and the token bucket algorithm.

---

## Overview

This project demonstrates a backend system where all client requests pass through an API Gateway that enforces authentication and rate limiting before routing them to downstream services.

The system is designed to handle high concurrency using a non-blocking architecture and ensures controlled traffic flow by limiting requests to a fixed rate per client.

---

## Architecture

<img width="1536" height="1024" alt="CRL" src="https://github.com/user-attachments/assets/d88ad239-bb61-43d3-83c6-7a39056b3331" />


### Request Flow

1. Client sends request with authentication token
2. Request is validated by the authentication service
3. API Gateway processes the request
4. Rate limiting logic is executed using Redis and Lua
5. If within limit → request is forwarded
6. If limit exceeded → request is rejected with HTTP 429

---

## Components

### api-gateway-service

Handles incoming requests and routes them to downstream services. Integrates rate limiting logic.

### auth-service

Responsible for validating authentication tokens using a reactive stack.

### comment-service / like-service / share-service

Example downstream services to demonstrate routing through the gateway.

### security-util

Shared utilities for authentication and security-related logic.

### k8s

Kubernetes configuration files for deployment.

### tests

Test cases for validating system behavior.

---

## Tech Stack

* Backend: Java
* Framework: Spring WebFlux
* Rate Limiting: Redis + Lua scripting
* Architecture: Microservices
* Containerization: Docker
* Orchestration: Kubernetes

---

## Project Structure

```
cloud-rate-limiter-platform/
│
├── api-gateway-service/
├── auth-service/
├── comment-service/
├── like-service/
├── share-service/
├── security-util/
├── k8s/
├── tests/
├── docker-compose.yml
└── pom.xml
```

---

## Rate Limiting Design

### Algorithm: Token Bucket

* Each client has a bucket of tokens
* Tokens are refilled at a fixed rate
* Each request consumes one token
* Requests are rejected when tokens are unavailable

### Why Token Bucket

* Allows controlled bursts
* Maintains smooth request flow
* Avoids fixed-window boundary spikes

---

## Redis + Lua Integration

Rate limiting requires atomic operations:

* Read token count
* Update token state

Lua scripts are used to ensure both operations execute atomically inside Redis, preventing race conditions under concurrent load.

---

## Setup and Installation

### Prerequisites

* Java 17+
* Redis
* Docker (optional)

### Run using Docker Compose

```bash
docker-compose up --build
```

### Run manually

```bash
git clone https://github.com/ayzonit/RateLimiter-APIGateway.git
cd RateLimiter-APIGateway
```

Start Redis:

```bash
redis-server
```

Run services:

```bash
./mvnw spring-boot:run
```

---

## API Behavior

### Successful Request

* Status: 200 OK

### Unauthorized Request

* Status: 401 Unauthorized

### Rate Limited Request

* Status: 429 Too Many Requests

---

## Future Improvements

* Dynamic rate limits per user tier
* Distributed tracing and observability
* Circuit breaker integration
* Centralized logging and monitoring
* Autoscaling with Kubernetes

---

## Author

Ayush Bhattacharjee
