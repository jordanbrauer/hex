# Generate database/factories/widget_factory.go for domain/widget
hex make factory widget --model=widget

# Infer the model from the factory name
hex make factory widget

# Preview the generated factory without writing
hex make factory widget --model=widget --dry-run
