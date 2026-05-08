FABRIC_DIR := infrastructure/fabric

.PHONY: fabric-up fabric-down fabric-clean channel-create cc-deploy demo api web monitoring-up monitoring-down

fabric-up:
	./$(FABRIC_DIR)/scripts/network.sh up

fabric-down:
	./$(FABRIC_DIR)/scripts/network.sh down

fabric-clean: monitoring-down
	./$(FABRIC_DIR)/scripts/network.sh clean

channel-create:
	./$(FABRIC_DIR)/scripts/createChannel.sh

cc-deploy:
	./$(FABRIC_DIR)/scripts/deployCC.sh

demo:
	./$(FABRIC_DIR)/scripts/demo.sh

api:
	cd applications/backend && go run .

web:
	cd applications/frontend && npm run dev

monitoring-up:
	docker compose -f $(FABRIC_DIR)/compose/compose-monitoring.yaml up -d

monitoring-down:
	docker compose -f $(FABRIC_DIR)/compose/compose-monitoring.yaml down --volumes --remove-orphans
