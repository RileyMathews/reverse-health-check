release tag:
    docker build -t registry.rileymathews.com/rileymathews/reverse-health-check:{{tag}} .
    docker push registry.rileymathews.com/rileymathews/reverse-health-check:{{tag}}
